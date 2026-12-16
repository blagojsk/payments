package payments

// Capability is one thing a [Provider] may or may not be able to do. Asking [Provider.Capabilities] is the
// whole answer to "does this provider do X", and calling an operation whose capability is not declared is an
// [*UnsupportedCapabilityError] rather than a null, a no-op or a plausible result that did nothing.
type Capability string

// The capabilities, in the order the Java enum declares them.
const (
	// CapabilityHostedCheckout is a provider-hosted payment page the buyer is redirected to.
	CapabilityHostedCheckout Capability = "HOSTED_CHECKOUT"
	// CapabilityRecurringCheckout is a hosted checkout that starts a subscription instead of a single charge.
	CapabilityRecurringCheckout Capability = "RECURRING_CHECKOUT"
	// CapabilityMachinePaymentURL is a machine-payable URL alongside the hosted page.
	CapabilityMachinePaymentURL Capability = "MACHINE_PAYMENT_URL"
	// CapabilityWebhookSignature is webhooks that carry a verifiable signature.
	CapabilityWebhookSignature Capability = "WEBHOOK_SIGNATURE"
	// CapabilityRefund is refunds, whole or partial.
	CapabilityRefund Capability = "REFUND"
	// CapabilitySubscriptions is subscriptions the provider bills itself.
	CapabilitySubscriptions Capability = "SUBSCRIPTIONS"
	// CapabilityCancelAtPeriodEnd is cancelling a subscription so access runs to the end of the paid period.
	CapabilityCancelAtPeriodEnd Capability = "CANCEL_AT_PERIOD_END"
	// CapabilityPlanChange is changing a live subscription's plan in place.
	CapabilityPlanChange Capability = "PLAN_CHANGE"
	// CapabilityReconcile is asking the provider for a subscription's current state.
	CapabilityReconcile Capability = "RECONCILE"
	// CapabilityTokenization is storing an instrument for later use without charging it.
	CapabilityTokenization Capability = "TOKENIZATION"
)

// AllCapabilities lists every capability in declaration order.
func AllCapabilities() []Capability {
	return []Capability{
		CapabilityHostedCheckout, CapabilityRecurringCheckout, CapabilityMachinePaymentURL,
		CapabilityWebhookSignature, CapabilityRefund, CapabilitySubscriptions,
		CapabilityCancelAtPeriodEnd, CapabilityPlanChange, CapabilityReconcile, CapabilityTokenization,
	}
}

// String is the capability's name, e.g. "REFUND".
func (c Capability) String() string { return string(c) }

// PeriodUnit is the unit of a recurring billing period.
type PeriodUnit string

// The period units.
const (
	PeriodDay   PeriodUnit = "DAY"
	PeriodWeek  PeriodUnit = "WEEK"
	PeriodMonth PeriodUnit = "MONTH"
	PeriodYear  PeriodUnit = "YEAR"
)

// SubscriptionStatus is where a subscription stands, in the vocabulary of this SPI.
type SubscriptionStatus string

// The subscription statuses. [StatusUnknown] is reserved for a status this SPI does not model; it is
// not a synonym for "nothing to report".
const (
	StatusActive     SubscriptionStatus = "ACTIVE"
	StatusTrialing   SubscriptionStatus = "TRIALING"
	StatusPastDue    SubscriptionStatus = "PAST_DUE"
	StatusCancelled  SubscriptionStatus = "CANCELLED"
	StatusExpired    SubscriptionStatus = "EXPIRED"
	StatusPaused     SubscriptionStatus = "PAUSED"
	StatusIncomplete SubscriptionStatus = "INCOMPLETE"
	StatusUnknown    SubscriptionStatus = "UNKNOWN"
)

// EffectiveTiming is when a cancellation or a plan change actually takes hold.
//
// The distinction is the whole reason a cancellation event carries a date at all. A subscriber who cancels
// [TimingAtPeriodEnd] has paid for time they have not used and is owed access until the date on the event; one
// cancelled [TimingImmediate]ly is owed nothing from now.
type EffectiveTiming string

// The timings.
const (
	// TimingImmediate is in force now; the date on the event is the moment it happened.
	TimingImmediate EffectiveTiming = "IMMEDIATE"
	// TimingAtPeriodEnd is in force when the current paid period ends; the date is that period's end.
	TimingAtPeriodEnd EffectiveTiming = "AT_PERIOD_END"
)
