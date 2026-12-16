package payments_test

import (
	"maps"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func TestPaymentIntent(t *testing.T) {
	coreRun(t, "refuses an absent merchant reference", func(t *testing.T) {
		_, err := payments.NewIntentBuilder("").Amount(coreTenEuro()).Build()
		coreRefuses(t, err, "merchantReference")
		amount := coreTenEuro()
		coreRefuses(t, payments.PaymentIntent{Amount: &amount}.Validate(), "merchantReference")
	})
	coreRun(t, "refuses a blank merchant reference", func(t *testing.T) {
		_, err := payments.NewIntentBuilder("   ").Amount(coreTenEuro()).Build()
		coreRefuses(t, err, "merchantReference")
	})
	coreRun(t, "refuses neither an amount nor a plan ref", func(t *testing.T) {
		_, err := payments.NewIntentBuilder("order-1").Build()
		coreRefuses(t, err, "amount")
		coreContains(t, "message", err.Error(), "planRef")
	})
	coreRun(t, "a blank plan ref does not count as present", func(t *testing.T) {
		_, err := payments.NewIntentBuilder("order-1").PlanRef("   ").Build()
		coreRefuses(t, err, "planRef")
	})
	coreRun(t, "a plan ref alone is enough", func(t *testing.T) {
		intent := coreMust(payments.NewIntentBuilder("order-1").PlanRef("plan-1").Build())
		coreEqual(t, "Amount is nil", intent.Amount == nil, true)
	})
	coreRun(t, "an invalid amount is refused", func(t *testing.T) {
		_, err := payments.NewIntentBuilder("order-1").Amount(payments.Money{Currency: "eur"}).Build()
		coreRefuses(t, err, "currency")
	})
	coreRun(t, "an invalid recurrence is refused", func(t *testing.T) {
		_, err := payments.NewIntentBuilder("order-1").Amount(coreTenEuro()).Recurrence(payments.Recurrence{PeriodLength: 0, Unit: payments.PeriodMonth}).Build()
		coreRefuses(t, err, "periodLength")
	})

	coreRun(t, "metadata is copied rather than aliased", func(t *testing.T) {
		source := map[string]string{"orderSource": "web"}
		intent := coreMust(payments.NewIntentBuilder("order-1").Amount(coreTenEuro()).Metadata(source).Build())

		source["orderSource"] = "mobile"
		source["extra"] = "value"

		want := map[string]string{"orderSource": "web"}
		if !maps.Equal(intent.Metadata, want) {
			t.Errorf("Metadata = %v, want %v", intent.Metadata, want)
		}
	})
	coreRun(t, "metadata is an empty map, never nil, when none was given", func(t *testing.T) {
		intent := coreMust(payments.NewIntentBuilder("order-1").Amount(coreTenEuro()).Build())
		coreEqual(t, "Metadata is non-nil", intent.Metadata != nil, true)
		coreEqual(t, "Metadata length", len(intent.Metadata), 0)
	})

	coreRun(t, "IsRecurring is false for an amount-only intent", func(t *testing.T) {
		intent := coreMust(payments.NewIntentBuilder("order-1").Amount(coreTenEuro()).Build())
		coreEqual(t, "IsRecurring", intent.IsRecurring(), false)
	})
	coreRun(t, "IsRecurring is true for a plan-ref-only intent", func(t *testing.T) {
		intent := coreMust(payments.NewIntentBuilder("order-1").PlanRef("plan-1").Build())
		coreEqual(t, "IsRecurring", intent.IsRecurring(), true)
	})
	coreRun(t, "IsRecurring is true for a recurrence-only intent", func(t *testing.T) {
		intent := coreMust(payments.NewIntentBuilder("order-1").Amount(coreTenEuro()).Recurrence(payments.Monthly()).Build())
		coreEqual(t, "IsRecurring", intent.IsRecurring(), true)
	})
	coreRun(t, "IsRecurring is true when both a plan ref and a recurrence are present", func(t *testing.T) {
		intent := coreMust(payments.NewIntentBuilder("order-1").PlanRef("plan-1").Recurrence(payments.Monthly()).Build())
		coreEqual(t, "IsRecurring", intent.IsRecurring(), true)
	})

	coreRun(t, "the builder sets every field", func(t *testing.T) {
		amount := coreTenEuro()
		recurrence := payments.Monthly()
		customer := payments.CustomerWithEmail("buyer@example.com")
		metadata := map[string]string{"orderSource": "web"}

		intent := coreMust(payments.NewIntentBuilder("order-1").
			Amount(amount).
			PlanRef("plan-1").
			Recurrence(recurrence).
			Description("Gold membership").
			SuccessURL("https://example.com/success").
			CancelURL("https://example.com/cancel").
			ErrorURL("https://example.com/error").
			CallbackURL("https://example.com/callback").
			Customer(customer).
			Metadata(metadata).
			Build())

		coreEqual(t, "MerchantReference", intent.MerchantReference, "order-1")
		coreSameMoney(t, "Amount", intent.Amount, amount)
		coreEqual(t, "PlanRef", intent.PlanRef, "plan-1")
		coreEqual(t, "Recurrence present", intent.Recurrence != nil, true)
		coreEqual(t, "Recurrence", *intent.Recurrence, recurrence)
		coreEqual(t, "Description", intent.Description, "Gold membership")
		coreEqual(t, "SuccessURL", intent.SuccessURL, "https://example.com/success")
		coreEqual(t, "CancelURL", intent.CancelURL, "https://example.com/cancel")
		coreEqual(t, "ErrorURL", intent.ErrorURL, "https://example.com/error")
		coreEqual(t, "CallbackURL", intent.CallbackURL, "https://example.com/callback")
		coreEqual(t, "Customer present", intent.Customer != nil, true)
		coreEqual(t, "Customer", *intent.Customer, customer)
		if !maps.Equal(intent.Metadata, metadata) {
			t.Errorf("Metadata = %v, want %v", intent.Metadata, metadata)
		}
	})
	coreRun(t, "URLs sets all four URLs at once", func(t *testing.T) {
		intent := coreMust(payments.NewIntentBuilder("order-1").
			Amount(coreTenEuro()).
			URLs("https://example.com/success", "https://example.com/cancel",
				"https://example.com/error", "https://example.com/callback").
			Build())

		coreEqual(t, "SuccessURL", intent.SuccessURL, "https://example.com/success")
		coreEqual(t, "CancelURL", intent.CancelURL, "https://example.com/cancel")
		coreEqual(t, "ErrorURL", intent.ErrorURL, "https://example.com/error")
		coreEqual(t, "CallbackURL", intent.CallbackURL, "https://example.com/callback")
	})
	coreRun(t, "the builder does not alias the caller's amount or customer", func(t *testing.T) {
		amount := coreTenEuro()
		customer := payments.CustomerWithEmail("buyer@example.com")
		builder := payments.NewIntentBuilder("order-1").Amount(amount).Customer(customer)
		amount.Currency = "USD"
		customer.Email = "other@example.com"
		intent := coreMust(builder.Build())
		coreEqual(t, "Amount currency", intent.Amount.Currency, "EUR")
		coreEqual(t, "Customer email", intent.Customer.Email, "buyer@example.com")
	})
}
