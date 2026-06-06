package wallet

import "net/http"

// APIError is a business-rule error carrying everything needed to render the
// structured JSON error the spec requires. It is NOT an HTTP 500 — these are
// expected, client-facing conditions.
type APIError struct {
	HTTPStatus int    `json:"-"`
	Code       string `json:"error"`
	Message    string `json:"message"`
	WalletID   string `json:"wallet_id,omitempty"`
	Balance    *int64 `json:"balance,omitempty"`
}

// Error satisfies the built-in error interface, so an *APIError flows through
// normal Go error propagation and is type-asserted at the HTTP boundary.
func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func errWalletNotFound(walletID string) *APIError {
	return &APIError{HTTPStatus: http.StatusNotFound, Code: "wallet_not_found",
		Message: "wallet " + walletID + " does not exist", WalletID: walletID}
}

func errCurrencyMismatch(walletID, walletCur, reqCur string) *APIError {
	return &APIError{HTTPStatus: http.StatusUnprocessableEntity, Code: "currency_mismatch",
		Message: "wallet currency " + walletCur + " does not match request currency " + reqCur, WalletID: walletID}
}

func errInsufficientFunds(walletID string, balance, requested int64) *APIError {
	b := balance
	return &APIError{HTTPStatus: http.StatusUnprocessableEntity, Code: "insufficient_funds",
		Message:  "wallet balance " + itoa(balance) + " kobo is less than requested " + itoa(requested) + " kobo",
		WalletID: walletID, Balance: &b}
}

func errIdempotencyConflict(walletID string) *APIError {
	return &APIError{HTTPStatus: http.StatusConflict, Code: "idempotency_conflict",
		Message: "idempotency key was already used with a different request body", WalletID: walletID}
}

func errDuplicateSuspected(walletID string, secondsAgo int) *APIError {
	return &APIError{HTTPStatus: http.StatusConflict, Code: "duplicate_suspected",
		Message: "a similar transaction for this wallet was processed " + itoa(int64(secondsAgo)) +
			"s ago; if this is intentional, resend with \"confirm_duplicate\": true",
		WalletID: walletID}
}

func errValidation(msg string) *APIError {
	return &APIError{HTTPStatus: http.StatusBadRequest, Code: "invalid_request", Message: msg}
}