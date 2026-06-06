package wallet

// System (non-wallet) accounts that form the counter-leg of a double-entry
// transaction, namespaced per currency so each currency's books balance alone.
func settlementAccount(currency string) string { return "system:settlement:" + currency }
func payableAccount(currency string) string    { return "system:payable:" + currency }