package wallet

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

// duplicateWindow is how long a same-payload/different-key request is treated
// as a suspected accidental duplicate.
const duplicateWindow = 60 * time.Second

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service { return &Service{db: db} }

// Fund credits a wallet and records a double-entry ledger, idempotently.
func (s *Service) Fund(ctx context.Context, walletID string, req FundRequest) (*FundResponse, error) {
	if err := validateFund(req); err != nil {
		return nil, err
	}

	bodyHash := fundBodyHash(req)
	fingerprint := fundFingerprint(walletID, req)

	var out FundResponse
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// 1. Lock the wallet row (serializes concurrent ops on this wallet).
		wr, err := lockWallet(ctx, tx, walletID)
		if err != nil {
			return err
		}
		if wr == nil {
			return errWalletNotFound(walletID)
		}

		// 2. Exact idempotency (same key): replay or conflict.
		replayed, err := s.loadReplay(ctx, tx, OpFund, req.IdempotencyKey, bodyHash, walletID, &out)
		if err != nil {
			return err
		}
		if replayed {
			return nil
		}

		// 3. Currency must match the wallet.
		if wr.Currency != req.Currency {
			return errCurrencyMismatch(walletID, wr.Currency, req.Currency)
		}

		// 4. Duplicate-suppression window (different key, same payload). A
		//    heuristic: we hold the wallet lock, so a concurrent near-duplicate
		//    serializes behind us and reliably sees the committed row. Skipped
		//    when the caller has explicitly confirmed.
		if !req.ConfirmDuplicate {
			at, dup, err := findRecentDuplicate(ctx, tx, OpFund, walletID, fingerprint, req.IdempotencyKey, time.Now().Add(-duplicateWindow))
			if err != nil {
				return err
			}
			if dup {
				return errDuplicateSuspected(walletID, int(time.Since(at).Seconds()))
			}
		}

		// 5. Double-entry: debit settlement, credit wallet.
		txnID := newID("txn")
		if err := insertLedgerEntry(ctx, tx, txnID, settlementAccount(wr.Currency), DirectionDebit, req.Amount, wr.Currency, OpFund); err != nil {
			return err
		}
		if err := insertLedgerEntry(ctx, tx, txnID, walletID, DirectionCredit, req.Amount, wr.Currency, OpFund); err != nil {
			return err
		}

		// 6. Move the materialised balance in the same transaction.
		if err := applyBalanceDelta(ctx, tx, walletID, req.Amount); err != nil {
			return err
		}

		out = FundResponse{WalletID: walletID, Balance: wr.Balance + req.Amount, Currency: wr.Currency, TransactionID: txnID}

		// 7. Persist the idempotent result (with fingerprint for the window).
		return s.saveResult(ctx, tx, OpFund, req.IdempotencyKey, bodyHash, fingerprint, walletID, http.StatusCreated, &out)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}


// Payout debits a wallet, writes the mirror ledger, and records a pending
// disbursement for a downstream worker. Reuses the same transaction and
// idempotency machinery as Fund.
func (s *Service) Payout(ctx context.Context, walletID string, req PayoutRequest) (*PayoutResponse, error) {
	if err := validatePayout(req); err != nil {
		return nil, err
	}

	bodyHash := payoutBodyHash(req)
	fingerprint := payoutFingerprint(walletID, req)

	var out PayoutResponse
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// 1. Lock the wallet row.
		wr, err := lockWallet(ctx, tx, walletID)
		if err != nil {
			return err
		}
		if wr == nil {
			return errWalletNotFound(walletID)
		}

		// 2. Exact idempotency (same key): replay or conflict.
		replayed, err := s.loadReplay(ctx, tx, OpPayout, req.IdempotencyKey, bodyHash, walletID, &out)
		if err != nil {
			return err
		}
		if replayed {
			return nil
		}

		// 3. Currency must match.
		if wr.Currency != req.Currency {
			return errCurrencyMismatch(walletID, wr.Currency, req.Currency)
		}

		// 4. Hard rule: sufficient funds. Checked before the 
		//    duplicate window, because a payout that cannot succeed should not
		//    proceed to duplicate analysis. The DB CHECK (balance >= 0) backs
		//    this up if anything slips past.
		if wr.Balance < req.Amount {
			return errInsufficientFunds(walletID, wr.Balance, req.Amount)
		}

		// 5. Duplicate-suppression window (different key, same payload).
		if !req.ConfirmDuplicate {
			at, dup, err := findRecentDuplicate(ctx, tx, OpPayout, walletID, fingerprint, req.IdempotencyKey, time.Now().Add(-duplicateWindow))
			if err != nil {
				return err
			}
			if dup {
				return errDuplicateSuspected(walletID, int(time.Since(at).Seconds()))
			}
		}

		// 6. Double-entry: debit the wallet, credit the system payable account.
		txnID := newID("txn")
		if err := insertLedgerEntry(ctx, tx, txnID, walletID, DirectionDebit, req.Amount, wr.Currency, OpPayout); err != nil {
			return err
		}
		if err := insertLedgerEntry(ctx, tx, txnID, payableAccount(wr.Currency), DirectionCredit, req.Amount, wr.Currency, OpPayout); err != nil {
			return err
		}

		// 7. Debit the materialised balance.
		if err := applyBalanceDelta(ctx, tx, walletID, -req.Amount); err != nil {
			return err
		}

		// 8. Record the pending disbursement instruction.
		disbursementID := newID("dsb")
		if err := insertDisbursement(ctx, tx, disbursementID, walletID, req.Amount, wr.Currency, req.DestinationBank, req.AccountNumber, req.Description); err != nil {
			return err
		}

		out = PayoutResponse{
			DisbursementID: disbursementID,
			WalletID:       walletID,
			Balance:        wr.Balance - req.Amount,
			Currency:       wr.Currency,
			Status:         "pending",
			TransactionID:  txnID,
		}

		// 9. Persist the idempotent result.
		return s.saveResult(ctx, tx, OpPayout, req.IdempotencyKey, bodyHash, fingerprint, walletID, http.StatusCreated, &out)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// inTx runs fn inside a transaction, committing on success and rolling back on
// any error or panic.
func (s *Service) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Service) loadReplay(ctx context.Context, tx *sql.Tx, op Operation, key, reqHash, walletID string, out any) (bool, error) {
	prior, err := findIdempotent(ctx, tx, op, key)
	if err != nil {
		return false, err
	}
	if prior == nil {
		return false, nil
	}
	if prior.RequestHash != reqHash {
		return false, errIdempotencyConflict(walletID)
	}
	if err := json.Unmarshal(prior.Body, out); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) saveResult(ctx context.Context, tx *sql.Tx, op Operation, key, reqHash, fingerprint, walletID string, status int, out any) error {
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	if err := saveIdempotent(ctx, tx, op, key, walletID, reqHash, fingerprint, status, body); err != nil {
		if isUniqueViolation(err) {
			return errIdempotencyConflict(walletID)
		}
		return err
	}
	return nil
}