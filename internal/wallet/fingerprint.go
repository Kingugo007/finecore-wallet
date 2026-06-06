package wallet

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

func sha256hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// fundBodyHash hashes the meaningful body of a fund request to detect the same
// idempotency key being reused with a DIFFERENT body. The idempotency key and
// the control flag (confirm_duplicate) are deliberately excluded.
func fundBodyHash(r FundRequest) string {
	return sha256hex(fmt.Sprintf("fund|%d|%s|%s", r.Amount, r.Currency, r.Description))
}

// fundFingerprint is the SEMANTIC identity of the money movement, used for the
// duplicate-suppression window. Free-text description is excluded on purpose:
// two transfers of the same amount/currency to the same wallet are "the same
// intent" regardless of the note attached.
func fundFingerprint(walletID string, r FundRequest) string {
	return sha256hex(fmt.Sprintf("fund|%s|%d|%s", walletID, r.Amount, r.Currency))
}

// payoutBodyHash detects the same payout key reused with a DIFFERENT body.
func payoutBodyHash(r PayoutRequest) string {
	return sha256hex(fmt.Sprintf("payout|%d|%s|%s|%s|%s",
		r.Amount, r.Currency, r.DestinationBank, r.AccountNumber, r.Description))
}

// payoutFingerprint is the semantic identity of a payout. Destination bank and
// account ARE part of the intent (paying A vs B differs), so they're included;
// the free-text description is excluded.
func payoutFingerprint(walletID string, r PayoutRequest) string {
	return sha256hex(fmt.Sprintf("payout|%s|%d|%s|%s|%s",
		walletID, r.Amount, r.Currency, r.DestinationBank, r.AccountNumber))
}