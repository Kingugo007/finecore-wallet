package wallet

func validateFund(req FundRequest) error {
	if req.IdempotencyKey == "" {
		return errValidation("idempotency_key is required")
	}
	if req.Amount <= 0 {
		return errValidation("amount must be a positive integer in minor units")
	}
	if req.Currency == "" {
		return errValidation("currency is required")
	}
	return nil
}

func validatePayout(req PayoutRequest) error {
	if req.IdempotencyKey == "" {
		return errValidation("idempotency_key is required")
	}
	if req.Amount <= 0 {
		return errValidation("amount must be a positive integer in minor units")
	}
	if req.Currency == "" {
		return errValidation("currency is required")
	}
	if req.DestinationBank == "" {
		return errValidation("destination_bank is required")
	}
	if req.AccountNumber == "" {
		return errValidation("account_number is required")
	}
	return nil
}