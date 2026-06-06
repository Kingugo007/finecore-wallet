package wallet

import (
	"context"
	"database/sql"
	"errors"
)

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// walletRow is the minimal wallet state the service needs to make decisions.
type walletRow struct {
	ID       string
	Currency string
	Balance  int64
}

// lockWallet reads a wallet FOR UPDATE, taking a row-level lock held until the
// surrounding transaction commits or rolls back. Concurrent fund/payout calls
// on the SAME wallet serialize here — this is what makes the read-check-write
// of the balance safe under concurrency.
func lockWallet(ctx context.Context, q querier, walletID string) (*walletRow, error) {
	var wr walletRow
	err := q.QueryRowContext(ctx,
		`SELECT id, currency, balance
		   FROM wallets
		  WHERE id = $1
		  FOR UPDATE`,
		walletID,
	).Scan(&wr.ID, &wr.Currency, &wr.Balance)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &wr, nil
}

func applyBalanceDelta(ctx context.Context, q querier, walletID string, delta int64) error {
	_, err := q.ExecContext(ctx,
		`UPDATE wallets
		    SET balance = balance + $1, updated_at = now()
		  WHERE id = $2`,
		delta, walletID,
	)
	return err
}

// insertLedgerEntry appends one immutable leg of a double-entry transaction.
func insertLedgerEntry(ctx context.Context, q querier, txnID, accountID, direction string, amount int64, currency string, op Operation) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO ledger_entries
		    (transaction_id, account_id, direction, amount, currency, operation)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		txnID, accountID, direction, amount, currency, string(op),
	)
	return err
}

// insertDisbursement records a payout instruction in 'pending' for a downstream
// worker (the worker itself is out of scope).
func insertDisbursement(ctx context.Context, q querier, id, walletID string, amount int64, currency, bank, account, description string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO disbursements
		    (id, wallet_id, amount, currency, destination_bank, account_number, status, description)
		 VALUES ($1, $2, $3, $4, $5, $6, 'pending', $7)`,
		id, walletID, amount, currency, bank, account, description,
	)
	return err
}