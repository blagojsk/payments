package bankart_test

import (
	"errors"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

// Java's PeriodUnit enum was exhaustive, so an unrecognised unit could not exist there; a Go string type can carry
// one, and silently billing it as a year would be the worst answer.
func TestPVAnUnknownPeriodUnitIsRefusedByName(t *testing.T) {
	provider := pvProvider(t, pvNewGateway(t))
	amount, err := payments.MoneyOf("9.99", "EUR")
	if err != nil {
		t.Fatal(err)
	}
	intent, err := payments.NewIntentBuilder("order-1").
		Amount(amount).
		Recurrence(payments.Recurrence{PeriodLength: 1, Unit: payments.PeriodUnit("FORTNIGHT")}).
		Build()
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.StartCheckout(intent)

	var refused *payments.ProviderError
	if !errors.As(err, &refused) || refused.OutcomeUnknown {
		t.Fatalf("expected a refusal naming the unit, got %v", err)
	}
}
