package bankart

import "github.com/blagojsk/payments/golang/payments"

// MaxAmountScale is the most decimals the gateway accepts in an amount: "decimals separated by ., max. 3
// decimals".
//
// Amounts travel as JSON strings rather than numbers and are written with [payments.Decimal.String], so a value
// carrying an exponent (which payments.MustDecimal("9.99E+2") legitimately does) is never transmitted in
// scientific notation.
const MaxAmountScale = 3

// requireValidAmount rejects an over-precise amount at construction, where the caller can still see why, instead
// of letting the gateway reject it as a 1002 minutes later. A nil amount is an absent one and passes.
func requireValidAmount(amount *payments.Decimal, field string) error {
	if amount == nil {
		return nil
	}
	if amount.Scale() > MaxAmountScale {
		return payments.InvalidArgument(field, "%s must have at most %d decimals, got %s",
			field, MaxAmountScale, amount.String())
	}
	return nil
}
