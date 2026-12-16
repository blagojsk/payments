package payments

import "slices"

// Provider is one payment provider, spoken through this SPI's vocabulary rather than its own.
//
// An implementation is an ADAPTER over a provider's client, not a replacement for it. The client stays public and
// reachable and a caller who has deliberately chosen one gateway reaches for it directly. What this interface buys
// is the code that must not know which gateway it is: a checkout handler, a webhook endpoint, a nightly reconcile.
//
// # Not every provider does everything
//
// [Provider.Capabilities] is the whole answer to that, and it is a question to ASK rather than to discover.
// Calling an operation whose [Capability] is not declared returns an [*UnsupportedCapabilityError] naming the
// capability: never a nil result, never a no-op, and never a plausible-looking result that quietly did nothing.
//
// # What every implementation promises
//
//   - Nothing provider-shaped escapes. Every native error is translated at this boundary into the [ErrPayment]
//     family, so a caller can check one sentinel and be done. A caller reaching below the SPI accepts the
//     gateway's own errors along with its own richer types.
//   - Verification is not optional. HandleWebhook verifies before it parses, and an unverifiable request is a
//     [*WebhookVerificationError], never a parsed event with a warning attached.
//   - Safe for concurrent use. Build one and share it.
type Provider interface {
	// ID is a stable, lower-case identifier for this provider, "bankart". It is what a registry keys on, what
	// every event header carries, and what appears on every error this adapter raises.
	ID() string

	// Capabilities is what this provider can do, in declaration order. Constant for the life of the instance:
	// the catalogue is a property of the ADAPTER, not of the merchant account behind it. An account not entitled
	// to refunds still gets [CapabilityRefund] here and a refusal from the provider at call time, because the
	// alternative is a probe request on startup against a live payments API.
	Capabilities() []Capability

	// StartCheckout starts a hosted checkout and returns somewhere to send the buyer.
	//
	// Persist [RedirectTarget.CheckoutRef] against your order before redirecting. An intent that
	// [PaymentIntent.IsRecurring] needs [CapabilityRecurringCheckout]; the adapter refuses by name rather than
	// quietly selling a one-off charge instead of a subscription.
	//
	// Errors: [*DeclinedError] if the provider refused the payment itself; [*ProviderError] if the request was
	// rejected or the call failed (check OutcomeUnknown before retrying anything); [*UnsupportedCapabilityError]
	// if this provider cannot serve this kind of intent.
	StartCheckout(intent PaymentIntent) (RedirectTarget, error)

	// HandleWebhook verifies an inbound webhook and turns it into one [Event].
	//
	// Verification happens FIRST and unconditionally. A request that does not authenticate is a
	// [*WebhookVerificationError] whose Reason names the component that failed, and nothing in the payload has
	// been read, let alone acted on.
	//
	// A webhook this SPI has no event for is an [UnknownEvent] carrying the raw payload: a verified fact we cannot
	// interpret is still a fact, and dropping it would lose an audit trail. Answer the request with the event's
	// acknowledgement, and only after the event is durably recorded: acknowledging first turns a crash into a
	// payment you never hear about again.
	HandleWebhook(webhook InboundWebhook) (Event, error)

	// Reconcile is the provider's current view of one subscription, asked rather than waited for. It needs
	// [CapabilityReconcile]. This is the answer to webhooks not being a complete history: a licence gate that
	// polls this stays correct without trusting delivery.
	Reconcile(subscriptionRef string) (SubscriptionSnapshot, error)

	// CancelSubscription cancels a subscription and returns its state afterwards.
	//
	// atPeriodEnd needs [CapabilityCancelAtPeriodEnd]; a provider that can only cancel immediately refuses it
	// rather than cancelling immediately and calling it done, which would take away access somebody has paid for.
	// The returned snapshot carries EffectiveCancelDate, the date access is owed until. Read it; do not assume
	// "now".
	CancelSubscription(subscriptionRef string, atPeriodEnd bool) (SubscriptionSnapshot, error)

	// Refund refunds a payment, in whole or in part. It needs [CapabilityRefund]. A refund is a new movement of
	// money rather than an undo, which is why it answers with a [RefundReceipt].
	Refund(request RefundRequest) (RefundReceipt, error)
}

// Supports reports whether p declares capability.
func Supports(p Provider, capability Capability) bool {
	return slices.Contains(p.Capabilities(), capability)
}
