package payments_test

import (
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func TestMoney(t *testing.T) {
	ten := payments.DecimalFromInt(10)

	// Java's "refuses a null amount" has no Go counterpart: Decimal is a value, and its zero value is the number 0.
	coreRun(t, "the zero value of the amount is the number zero", func(t *testing.T) {
		money := coreMust(payments.NewMoney(payments.Decimal{}, "EUR"))
		coreEqual(t, "AmountString", money.AmountString(), "0")
		coreEqual(t, "IsZero", money.Amount.IsZero(), true)
	})

	coreRun(t, "refuses an absent currency", func(t *testing.T) {
		_, err := payments.NewMoney(ten, "")
		coreRefuses(t, err, "currency")
	})
	coreRun(t, "refuses a currency shorter than three letters", func(t *testing.T) {
		_, err := payments.NewMoney(ten, "EU")
		coreRefuses(t, err, "currency")
	})
	coreRun(t, "refuses a currency longer than three letters", func(t *testing.T) {
		_, err := payments.NewMoney(ten, "EURO")
		coreRefuses(t, err, "currency")
	})
	coreRun(t, "refuses a lower-case currency", func(t *testing.T) {
		_, err := payments.NewMoney(ten, "eur")
		coreRefuses(t, err, "currency")
	})
	coreRun(t, "refuses a currency made of digits", func(t *testing.T) {
		_, err := payments.NewMoney(ten, "123")
		coreRefuses(t, err, "currency")
	})
	coreRun(t, "refuses a currency with a non-ASCII letter", func(t *testing.T) {
		_, err := payments.NewMoney(ten, "EUÉ")
		coreRefuses(t, err, "currency")
	})
	coreRun(t, "accepts a three-letter upper-case currency", func(t *testing.T) {
		money := coreMust(payments.NewMoney(ten, "EUR"))
		coreEqual(t, "Currency", money.Currency, "EUR")
	})
	coreRun(t, "Validate applies the same refusal to a literal", func(t *testing.T) {
		coreRefuses(t, payments.Money{Amount: ten, Currency: "eur"}.Validate(), "currency")
		coreEqual(t, "valid literal", payments.Money{Amount: ten, Currency: "EUR"}.Validate() == nil, true)
	})

	coreRun(t, "refuses a negative exponent", func(t *testing.T) {
		_, err := payments.MoneyOfMinorUnits(1999, -1, "EUR")
		coreRefuses(t, err, "exponent")
	})
	coreRun(t, "MoneyOfMinorUnits converts into the decimal the exponent implies", func(t *testing.T) {
		money := coreMust(payments.MoneyOfMinorUnits(1999, 2, "EUR"))
		coreEqual(t, "AmountString", money.AmountString(), "19.99")
	})
	coreRun(t, "MoneyOfMinorUnits with exponent zero is the whole number", func(t *testing.T) {
		money := coreMust(payments.MoneyOfMinorUnits(500, 0, "MKD"))
		coreEqual(t, "AmountString", money.AmountString(), "500")
	})
	coreRun(t, "MoneyOfMinorUnits refuses a bad currency", func(t *testing.T) {
		_, err := payments.MoneyOfMinorUnits(1999, 2, "euro")
		coreRefuses(t, err, "currency")
	})

	coreRun(t, "AmountString never prints an exponent", func(t *testing.T) {
		money := coreMust(payments.NewMoney(payments.MustDecimal("9.99E+2"), "EUR"))
		coreEqual(t, "AmountString", money.AmountString(), "999")
	})
	coreRun(t, "MoneyOf parses a plain decimal string", func(t *testing.T) {
		money := coreMust(payments.MoneyOf("19.99", "EUR"))
		coreEqual(t, "AmountString", money.AmountString(), "19.99")
		coreEqual(t, "Currency", money.Currency, "EUR")
	})
	coreRun(t, "MoneyOf refuses text that is not a number", func(t *testing.T) {
		_, err := payments.MoneyOf("ten", "EUR")
		coreRefusesField(t, err, "amount")
	})
	coreRun(t, "MoneyOf refuses a bad currency", func(t *testing.T) {
		_, err := payments.MoneyOf("10", "EU")
		coreRefuses(t, err, "currency")
	})

	coreRun(t, "a zero or negative amount is legal", func(t *testing.T) {
		zero := coreMust(payments.NewMoney(payments.DecimalFromInt(0), "EUR"))
		negative := coreMust(payments.NewMoney(payments.DecimalFromInt(-5), "EUR"))
		coreEqual(t, "zero", zero.Amount.Cmp(payments.DecimalFromInt(0)), 0)
		coreEqual(t, "negative", negative.Amount.Cmp(payments.DecimalFromInt(-5)), 0)
		coreEqual(t, "negative sign", negative.Amount.Sign(), -1)
	})

	coreRun(t, "Equal is record equality: same scale and same currency", func(t *testing.T) {
		a := coreMust(payments.MoneyOf("9.99", "EUR"))
		same := coreMust(payments.MoneyOf("9.99", "EUR"))
		otherScale := coreMust(payments.MoneyOf("9.990", "EUR"))
		otherCurrency := coreMust(payments.MoneyOf("9.99", "USD"))
		coreEqual(t, "same", a.Equal(same), true)
		coreEqual(t, "other scale", a.Equal(otherScale), false)
		coreEqual(t, "other currency", a.Equal(otherCurrency), false)
	})
	coreRun(t, "String renders amount and currency", func(t *testing.T) {
		money := coreMust(payments.MoneyOf("19.99", "EUR"))
		coreEqual(t, "String", money.String(), "19.99 EUR")
	})
}
