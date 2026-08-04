package domain

// Money is an amount in the currency's minor unit (e.g. cents for USD).
// Never use float for monetary values.
type Money struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}
