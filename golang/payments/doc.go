// Package payments is a provider-neutral payments SPI: the [Provider] interface, the checkout, refund and
// subscription values it speaks, the sealed [Event] family a verified webhook becomes, and the typed
// refusals every adapter raises.
//
// It is the Go counterpart of the Java artifact payments-core, with the same contract: the same
// refusals, the same defensive copies, the same capability gating. It has no dependency outside the
// standard library, which is the package's promise rather than a nicety.
//
// # Absent values
//
// Java's null is spelled three ways here. An optional string, URL or reference that is empty is absent.
// An optional [time.Time] that [time.Time.IsZero] is absent. An optional number or flag is a pointer
// that is nil when absent, so that a zero the caller chose stays distinguishable from nothing chosen.
//
// # Refusals
//
// A constructor or builder that refuses its input returns an error that matches [ErrInvalidArgument] with
// [errors.Is] and whose message names the offending field. Everything an adapter raises matches
// [ErrPayment]; the concrete types ([*DeclinedError], [*ProviderError], [*UnsupportedCapabilityError],
// [*WebhookVerificationError]) carry what a caller can act on.
package payments
