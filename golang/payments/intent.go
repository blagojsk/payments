package payments

import (
	"maps"
	"strings"
)

// PaymentIntent is what a caller needs to start a hosted checkout, independent of which [Provider] serves it.
//
// MerchantReference is the caller's own order or subscription identifier, and the field that matters most: it
// comes back on [CheckoutCompleted.MerchantReference], so reconciling an event against an order never needs a
// provider-specific id, and a webhook that arrives before the buyer's browser does is still matchable.
//
// # One-off or recurring
//
// A one-off checkout carries an Amount. A recurring one additionally carries a PlanRef, a Recurrence or both, and
// which of those an adapter requires is a property of the provider rather than of this value (see [Recurrence]).
// Every adapter refuses BY NAME (a [*ProviderError]) when it is handed a recurring intent it cannot express,
// rather than silently selling a one-off charge.
//
// At least one of Amount and PlanRef must be present: with neither, there is nothing to charge and nothing that
// knows what to charge.
type PaymentIntent struct {
	// MerchantReference is the caller's own identifier for this purchase; never blank.
	MerchantReference string
	// Amount is what to charge, or nil when PlanRef carries the price.
	Amount *Money
	// PlanRef is the provider's plan/product/link identifier, or empty for a plain amount.
	PlanRef string
	// Recurrence is the billing cadence, or nil for a one-off charge.
	Recurrence *Recurrence
	// Description is what the buyer is paying for, shown on the hosted page where supported.
	Description string
	// SuccessURL is where the buyer's browser lands after paying.
	SuccessURL string
	// CancelURL is where it lands if the buyer abandons the payment.
	CancelURL string
	// ErrorURL is where it lands after a failure; providers without a third URL reuse CancelURL.
	ErrorURL string
	// CallbackURL is where the provider POSTs its webhook for THIS checkout, where supported.
	CallbackURL string
	// Customer is what is known about the buyer, or nil.
	Customer *Customer
	// Metadata is free key/value pairs echoed back on events; possibly empty.
	Metadata map[string]string
}

// Validate refuses a blank merchant reference, an intent with neither an amount nor a plan reference, and an
// invalid recurrence. The builder applies it; call it on an intent built as a literal.
func (i PaymentIntent) Validate() error {
	if err := requireText(i.MerchantReference, "merchantReference"); err != nil {
		return err
	}
	if i.Amount == nil && strings.TrimSpace(i.PlanRef) == "" {
		return invalid("amount", "a payment intent needs either an amount or a planRef")
	}
	if i.Amount != nil {
		if err := i.Amount.Validate(); err != nil {
			return err
		}
	}
	if i.Recurrence != nil {
		return i.Recurrence.Validate()
	}
	return nil
}

// IsRecurring is true when this intent asks for a subscription rather than a single charge.
func (i PaymentIntent) IsRecurring() bool { return i.Recurrence != nil || i.PlanRef != "" }

// IntentBuilder builds a [PaymentIntent] around its merchant reference.
type IntentBuilder struct{ i PaymentIntent }

// NewIntentBuilder starts an intent for merchantReference.
func NewIntentBuilder(merchantReference string) *IntentBuilder {
	return &IntentBuilder{PaymentIntent{MerchantReference: merchantReference}}
}

// Amount sets what to charge.
func (b *IntentBuilder) Amount(v Money) *IntentBuilder { b.i.Amount = &v; return b }

// PlanRef sets the provider's plan reference.
func (b *IntentBuilder) PlanRef(v string) *IntentBuilder { b.i.PlanRef = v; return b }

// Recurrence sets the billing cadence.
func (b *IntentBuilder) Recurrence(v Recurrence) *IntentBuilder { b.i.Recurrence = &v; return b }

// Description sets what the buyer is paying for.
func (b *IntentBuilder) Description(v string) *IntentBuilder { b.i.Description = v; return b }

// URLs sets all four at once, which is what a hosted checkout almost always needs.
func (b *IntentBuilder) URLs(success, cancel, errorURL, callback string) *IntentBuilder {
	b.i.SuccessURL, b.i.CancelURL, b.i.ErrorURL, b.i.CallbackURL = success, cancel, errorURL, callback
	return b
}

// SuccessURL sets where the buyer lands after paying.
func (b *IntentBuilder) SuccessURL(v string) *IntentBuilder { b.i.SuccessURL = v; return b }

// CancelURL sets where the buyer lands after abandoning.
func (b *IntentBuilder) CancelURL(v string) *IntentBuilder { b.i.CancelURL = v; return b }

// ErrorURL sets where the buyer lands after a failure.
func (b *IntentBuilder) ErrorURL(v string) *IntentBuilder { b.i.ErrorURL = v; return b }

// CallbackURL sets where the provider POSTs its webhook.
func (b *IntentBuilder) CallbackURL(v string) *IntentBuilder { b.i.CallbackURL = v; return b }

// Customer sets what is known about the buyer.
func (b *IntentBuilder) Customer(v Customer) *IntentBuilder { b.i.Customer = &v; return b }

// Metadata sets the key/value pairs echoed back on events.
func (b *IntentBuilder) Metadata(v map[string]string) *IntentBuilder { b.i.Metadata = v; return b }

// Build validates and returns the intent. Its metadata is copied, never aliased, and is non-nil.
func (b *IntentBuilder) Build() (PaymentIntent, error) {
	i := b.i
	i.Metadata = copyMap(i.Metadata)
	if err := i.Validate(); err != nil {
		return PaymentIntent{}, err
	}
	return i, nil
}

// copyMap is a non-nil copy of m, the Go form of Map.copyOf with a null defaulting to an empty map.
func copyMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	maps.Copy(out, m)
	return out
}
