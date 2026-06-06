package wallet

type Operation string

const (
	OpFund   Operation = "fund"
	OpPayout Operation = "payout"
)

const (
	DirectionDebit  = "debit"
	DirectionCredit = "credit"
)

// ---- Requests  ----

// FundRequest is the body of POST /v1/wallets/{wallet_id}/fund.
type FundRequest struct {
	IdempotencyKey   string `json:"idempotency_key"`
	Amount           int64  `json:"amount"` // minor units (kobo); never a float
	Currency         string `json:"currency"`
	Description      string `json:"description"`
	ConfirmDuplicate bool   `json:"confirm_duplicate"`
}

// PayoutRequest is the body of POST /v1/wallets/{wallet_id}/payout.
type PayoutRequest struct {
	IdempotencyKey   string `json:"idempotency_key"`
	Amount           int64  `json:"amount"`
	Currency         string `json:"currency"`
	DestinationBank  string `json:"destination_bank"`
	AccountNumber    string `json:"account_number"`
	Description      string `json:"description"`
	ConfirmDuplicate bool   `json:"confirm_duplicate"`
}

// ---- Responses ----

// FundResponse is returned on a successful (or replayed) fund.
type FundResponse struct {
	WalletID      string `json:"wallet_id"`
	Balance       int64  `json:"balance"`
	Currency      string `json:"currency"`
	TransactionID string `json:"transaction_id"`
}

// PayoutResponse is returned on a successful (or replayed) payout.
type PayoutResponse struct {
	DisbursementID string `json:"disbursement_id"`
	WalletID       string `json:"wallet_id"`
	Balance        int64  `json:"balance"`
	Currency       string `json:"currency"`
	Status         string `json:"status"`
	TransactionID  string `json:"transaction_id"`
}