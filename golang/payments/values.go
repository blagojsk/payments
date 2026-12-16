package payments

import "time"

// RedirectTarget is where to send the buyer to pay, and the handle that ties the payment back to an order.
//
// Persist CheckoutRef against your order before redirecting. The webhook that decides whether the payment
// happened travels independently of the buyer's browser and may well arrive first.
type RedirectTarget struct {
	// RedirectURL is where to send the buyer; never blank.
	RedirectURL string
	// Iframe is true when the page is meant to be framed rather than navigated to.
	Iframe bool
	// MachinePaymentURL is a machine-payable URL, or empty.
	MachinePaymentURL string
	// CheckoutRef is the provider's identifier for this checkout.
	CheckoutRef string
}

// NewRedirectTarget refuses a blank redirect URL.
func NewRedirectTarget(redirectURL string, iframe bool, machinePaymentURL, checkoutRef string) (RedirectTarget, error) {
	t := RedirectTarget{RedirectURL: redirectURL, Iframe: iframe, MachinePaymentURL: machinePaymentURL, CheckoutRef: checkoutRef}
	return t, t.Validate()
}

// RedirectTargetOf is a plain full-page redirect with a checkout reference.
func RedirectTargetOf(redirectURL, checkoutRef string) (RedirectTarget, error) {
	return NewRedirectTarget(redirectURL, false, "", checkoutRef)
}

// Validate applies the same refusal as [NewRedirectTarget] to a RedirectTarget built as a literal.
func (t RedirectTarget) Validate() error { return requireText(t.RedirectURL, "redirectUrl") }

// MachinePayment is the machine-payable URL and whether there is one.
func (t RedirectTarget) MachinePayment() (string, bool) {
	return t.MachinePaymentURL, t.MachinePaymentURL != ""
}

// RefundReceipt is what a provider answers a refund with. A refund is a new movement of money rather than an
// undo: it has its own reference, its own timing and, for a card scheme, its own settlement.
type RefundReceipt struct {
	// RefundRef is the provider's identifier for the refund; never blank.
	RefundRef  string
	PaymentRef string
	Amount     Money
	// Pending is true when the provider has accepted the refund but not yet settled it.
	Pending bool
	// AcceptedAt is when the provider accepted it; required.
	AcceptedAt time.Time
}

// NewRefundReceipt refuses a blank refund reference and a missing acceptance time.
func NewRefundReceipt(refundRef, paymentRef string, amount Money, pending bool, acceptedAt time.Time) (RefundReceipt, error) {
	r := RefundReceipt{RefundRef: refundRef, PaymentRef: paymentRef, Amount: amount, Pending: pending, AcceptedAt: acceptedAt}
	return r, r.Validate()
}

// Validate applies the same refusals as [NewRefundReceipt] to a RefundReceipt built as a literal.
func (r RefundReceipt) Validate() error {
	if err := requireText(r.RefundRef, "refundRef"); err != nil {
		return err
	}
	if r.AcceptedAt.IsZero() {
		return invalid("acceptedAt", "acceptedAt must not be null")
	}
	return nil
}

// RefundRequest asks for a payment to be refunded, in whole or in part.
type RefundRequest struct {
	// PaymentRef is the provider's identifier for the payment; never blank.
	PaymentRef string
	// Amount is the part to refund; nil refunds the whole payment.
	Amount *Money
	// MerchantReference is the caller's own identifier for this refund, which is also the idempotency handle
	// for providers that take one.
	MerchantReference string
	Reason            string
}

// FullRefund refunds everything that was paid. An adapter whose provider cannot express "everything" refuses
// by name rather than inventing a total.
func FullRefund(paymentRef string) (RefundRequest, error) {
	r := RefundRequest{PaymentRef: paymentRef}
	return r, r.Validate()
}

// PartialRefund refunds amount.
func PartialRefund(paymentRef string, amount Money) (RefundRequest, error) {
	r := RefundRequest{PaymentRef: paymentRef, Amount: &amount}
	return r, r.Validate()
}

// Validate refuses a blank payment reference and, when an amount is named, an amount that is not a valid Money
// (the Go form of Java's partial refund refusing a null amount).
func (r RefundRequest) Validate() error {
	if err := requireText(r.PaymentRef, "paymentRef"); err != nil {
		return err
	}
	if r.Amount != nil {
		return r.Amount.Validate()
	}
	return nil
}

// WithMerchantReference returns a copy carrying the caller's reference.
func (r RefundRequest) WithMerchantReference(reference string) RefundRequest {
	r.MerchantReference = reference
	return r
}

// WithReason returns a copy carrying the reason.
func (r RefundRequest) WithReason(reason string) RefundRequest {
	r.Reason = reason
	return r
}

// IsFull reports whether no amount was named.
func (r RefundRequest) IsFull() bool { return r.Amount == nil }

// PartialAmount is the amount to refund and whether one was named.
func (r RefundRequest) PartialAmount() (Money, bool) {
	if r.Amount == nil {
		return Money{}, false
	}
	return *r.Amount, true
}

// SubscriptionSnapshot is a provider's view of one subscription at one moment.
type SubscriptionSnapshot struct {
	// SubscriptionRef is the provider's identifier; never blank.
	SubscriptionRef string
	Status          SubscriptionStatus
	// Plan is absent when its Ref is empty.
	Plan Plan
	// Amount is what each cycle charges, or nil.
	Amount *Money
	// CurrentPeriodEnd is the date access is owed until; zero when unknown.
	CurrentPeriodEnd time.Time
	// CancelAtPeriodEnd is true when a cancellation is pending the end of the paid period.
	CancelAtPeriodEnd bool
	// EffectiveCancelDate is the date a cancellation takes hold; zero when none.
	EffectiveCancelDate time.Time
	TrialEndsAt         time.Time
	CustomerRef         string
	// ObservedAt is when the provider was asked; required.
	ObservedAt time.Time
}

// Validate refuses a blank subscription reference, a missing status and a missing observation time.
func (s SubscriptionSnapshot) Validate() error {
	if err := requireText(s.SubscriptionRef, "subscriptionRef"); err != nil {
		return err
	}
	if s.Status == "" {
		return invalid("status", "status must not be null")
	}
	if s.ObservedAt.IsZero() {
		return invalid("observedAt", "observedAt must not be null")
	}
	return nil
}

// ActiveUntil is the end of the current paid period and whether it is known.
func (s SubscriptionSnapshot) ActiveUntil() (time.Time, bool) {
	return s.CurrentPeriodEnd, !s.CurrentPeriodEnd.IsZero()
}

// SnapshotBuilder builds a [SubscriptionSnapshot] around its three required parts.
type SnapshotBuilder struct{ s SubscriptionSnapshot }

// NewSnapshotBuilder starts a snapshot of subscriptionRef in status, observed at observedAt.
func NewSnapshotBuilder(subscriptionRef string, status SubscriptionStatus, observedAt time.Time) *SnapshotBuilder {
	return &SnapshotBuilder{SubscriptionSnapshot{SubscriptionRef: subscriptionRef, Status: status, ObservedAt: observedAt}}
}

// Plan sets the plan.
func (b *SnapshotBuilder) Plan(v Plan) *SnapshotBuilder { b.s.Plan = v; return b }

// Amount sets the per-cycle amount.
func (b *SnapshotBuilder) Amount(v *Money) *SnapshotBuilder { b.s.Amount = v; return b }

// CurrentPeriodEnd sets the end of the paid period.
func (b *SnapshotBuilder) CurrentPeriodEnd(v time.Time) *SnapshotBuilder {
	b.s.CurrentPeriodEnd = v
	return b
}

// CancelAtPeriodEnd sets whether a cancellation is pending the end of the period.
func (b *SnapshotBuilder) CancelAtPeriodEnd(v bool) *SnapshotBuilder {
	b.s.CancelAtPeriodEnd = v
	return b
}

// EffectiveCancelDate sets when a cancellation takes hold.
func (b *SnapshotBuilder) EffectiveCancelDate(v time.Time) *SnapshotBuilder {
	b.s.EffectiveCancelDate = v
	return b
}

// TrialEndsAt sets when the trial ends.
func (b *SnapshotBuilder) TrialEndsAt(v time.Time) *SnapshotBuilder { b.s.TrialEndsAt = v; return b }

// CustomerRef sets the provider's customer reference.
func (b *SnapshotBuilder) CustomerRef(v string) *SnapshotBuilder { b.s.CustomerRef = v; return b }

// Build validates and returns the snapshot.
func (b *SnapshotBuilder) Build() (SubscriptionSnapshot, error) {
	return b.s, b.s.Validate()
}
