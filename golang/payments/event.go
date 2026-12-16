package payments

import "time"

// Event is a verified webhook, turned into this SPI's vocabulary. It is a closed family: every implementation is
// in this package, so a type switch over the events listed here is exhaustive.
//
// The members are [CheckoutCompleted], [PaymentSucceeded], [PaymentFailed], [SubscriptionCreated],
// [SubscriptionRenewed], [SubscriptionPlanChanged], [SubscriptionCancelled], [SubscriptionExpired],
// [DunningExhausted], [TrialStarted], [TrialEnding], [Refunded], [ChargebackOpened], [ChargebackReversed] and
// [UnknownEvent]. Each holds its [EventHeader] in a Header field.
type Event interface {
	// eventHeader seals the interface to this package.
	eventHeader() EventHeader
}

// HeaderOf is the header of any event.
func HeaderOf(e Event) EventHeader { return e.eventHeader() }

// EventID is the provider's identifier for the event, which is what makes a redelivery deduplicable.
func EventID(e Event) string { return e.eventHeader().EventID }

// EventOccurredAt is when the event happened, as far as the provider says.
func EventOccurredAt(e Event) time.Time { return e.eventHeader().OccurredAt }

// Acknowledgement is the body to answer the provider's webhook request with, once the event is durably recorded.
// Empty when the provider wants no particular answer.
func Acknowledgement(e Event) string { return e.eventHeader().Acknowledgement }

// EventHeader is what every event carries, whatever it is about.
type EventHeader struct {
	// EventID is the provider's identifier for the event; never blank.
	EventID string
	// Provider is the id of the adapter that produced the event; never blank.
	Provider string
	// OccurredAt is when the event happened; required.
	OccurredAt time.Time
	// Acknowledgement is the response body the provider expects, "" when none.
	Acknowledgement string
	// RawPayload is the webhook body as received, "" when none. Keep it: a verified fact we cannot interpret is
	// still a fact.
	RawPayload string
}

// Validate refuses a blank event id or provider, and a missing occurrence time.
func (h EventHeader) Validate() error {
	if err := requireText(h.EventID, "eventId"); err != nil {
		return err
	}
	if err := requireText(h.Provider, "provider"); err != nil {
		return err
	}
	if h.OccurredAt.IsZero() {
		return invalid("occurredAt", "occurredAt must not be null")
	}
	return nil
}

// HeaderBuilder builds an [EventHeader] around its three required parts.
type HeaderBuilder struct{ h EventHeader }

// NewHeaderBuilder starts a header for eventID from provider at occurredAt.
func NewHeaderBuilder(eventID, provider string, occurredAt time.Time) *HeaderBuilder {
	return &HeaderBuilder{EventHeader{EventID: eventID, Provider: provider, OccurredAt: occurredAt}}
}

// Acknowledgement sets the response body the provider expects.
func (b *HeaderBuilder) Acknowledgement(v string) *HeaderBuilder { b.h.Acknowledgement = v; return b }

// RawPayload sets the webhook body as received.
func (b *HeaderBuilder) RawPayload(v string) *HeaderBuilder { b.h.RawPayload = v; return b }

// Build validates and returns the header.
func (b *HeaderBuilder) Build() (EventHeader, error) { return b.h, b.h.Validate() }

// requireHeader refuses a zero or invalid header, the Go form of a null one. The error names "header".
func requireHeader(h EventHeader) error {
	if h == (EventHeader{}) {
		return invalid("header", "header must not be null")
	}
	return h.Validate()
}

// UnknownEvent is a verified webhook this SPI has no event for. It carries the raw payload in its header.
type UnknownEvent struct {
	Header EventHeader
	// ProviderEventType is the provider's own name for what happened, or "".
	ProviderEventType string
}

func (e UnknownEvent) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header.
func (e UnknownEvent) Validate() error { return requireHeader(e.Header) }

// NewUnknownEvent refuses a missing header.
func NewUnknownEvent(header EventHeader, providerEventType string) (UnknownEvent, error) {
	e := UnknownEvent{Header: header, ProviderEventType: providerEventType}
	return e, e.Validate()
}

// CheckoutCompleted means the buyer finished a hosted checkout.
type CheckoutCompleted struct {
	Header EventHeader
	// CheckoutRef is the provider's identifier for the checkout, the one [RedirectTarget.CheckoutRef] carried.
	CheckoutRef string
	// MerchantReference is the caller's own order identifier from the [PaymentIntent].
	MerchantReference string
	Amount            *Money
	PaymentRef        string
	// Metadata is never nil.
	Metadata map[string]string
}

func (e CheckoutCompleted) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header.
func (e CheckoutCompleted) Validate() error { return requireHeader(e.Header) }

// CheckoutCompletedBuilder builds a [CheckoutCompleted] around its header and checkout reference.
type CheckoutCompletedBuilder struct{ e CheckoutCompleted }

// NewCheckoutCompletedBuilder starts the event.
func NewCheckoutCompletedBuilder(header EventHeader, checkoutRef string) *CheckoutCompletedBuilder {
	return &CheckoutCompletedBuilder{CheckoutCompleted{Header: header, CheckoutRef: checkoutRef}}
}

// MerchantReference sets the caller's own order identifier.
func (b *CheckoutCompletedBuilder) MerchantReference(v string) *CheckoutCompletedBuilder {
	b.e.MerchantReference = v
	return b
}

// Amount sets the amount paid.
func (b *CheckoutCompletedBuilder) Amount(v Money) *CheckoutCompletedBuilder {
	b.e.Amount = &v
	return b
}

// PaymentRef sets the provider's payment identifier.
func (b *CheckoutCompletedBuilder) PaymentRef(v string) *CheckoutCompletedBuilder {
	b.e.PaymentRef = v
	return b
}

// Metadata sets the key/value pairs echoed back from the intent.
func (b *CheckoutCompletedBuilder) Metadata(v map[string]string) *CheckoutCompletedBuilder {
	b.e.Metadata = v
	return b
}

// Build validates and returns the event, copying its metadata.
func (b *CheckoutCompletedBuilder) Build() (CheckoutCompleted, error) {
	e := b.e
	e.Metadata = copyMap(e.Metadata)
	return e, e.Validate()
}
