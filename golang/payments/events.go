package payments

import "time"

// The events below follow event.go's pattern: a struct holding its [EventHeader] first and the Java record's
// components after it, in the Java order; Validate repeating the record's compact-constructor refusals; and a
// builder whose constructor takes the required parts and whose setters take the rest.
//
// The Java null maps to the zero value: "" for a string, the zero time.Time for an Instant, a nil *Money for a
// Money, the zero Plan for a Plan, a nil *int for an Integer and "" for an enum. A required field left at its
// zero value is refused with an error that matches [ErrInvalidArgument] and names the field.

// requireStatusField refuses a missing subscription status.
func requireStatusField(s SubscriptionStatus) error {
	if s == "" {
		return invalid("status", "status must not be null")
	}
	return nil
}

// requireTimingField refuses a missing effective timing.
func requireTimingField(t EffectiveTiming) error {
	if t == "" {
		return invalid("timing", "timing must not be null")
	}
	return nil
}

// requireInstant refuses a zero time, the Go form of a null Instant, naming the field.
func requireInstant(t time.Time, field string) error {
	if t.IsZero() {
		return invalid(field, "%s must not be null", field)
	}
	return nil
}

// requirePlan refuses an absent plan, the Go form of a null one, naming the field.
func requirePlan(p Plan, field string) error {
	if p.IsZero() {
		return invalid(field, "%s must not be null", field)
	}
	return nil
}

// firstError returns the first non-nil error, so a Validate can list its refusals in order.
func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// optionalRef is a reference and whether there is one.
func optionalRef(ref string) (string, bool) { return ref, ref != "" }

// PaymentSucceeded means money moved. A charge the provider has settled or accepted as settled.
//
// It overlaps [CheckoutCompleted] on purpose and is not a substitute for it: a checkout is a thing the buyer did
// once, while a payment is a thing that also happens on every renewal, with no checkout anywhere near it. A
// consumer fulfilling orders keys on CheckoutCompleted; one keeping a ledger keys on this.
//
// SubscriptionRef is set when this payment was a subscription cycle and empty when it was a one-off. It is the
// field that tells a renewal from a purchase.
type PaymentSucceeded struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// PaymentRef is the provider's handle for the payment; never blank.
	PaymentRef string
	// MerchantReference is the caller's own identifier, or "" when the provider echoed none.
	MerchantReference string
	// Amount is what was charged, or nil.
	Amount *Money
	// SubscriptionRef is the subscription this cycle belongs to, or "" for a one-off charge.
	SubscriptionRef string
}

func (e PaymentSucceeded) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header and a blank payment reference.
func (e PaymentSucceeded) Validate() error {
	return firstError(requireHeader(e.Header), requireText(e.PaymentRef, "paymentRef"))
}

// Subscription is the subscription reference and whether there is one: present when this payment was a
// subscription cycle rather than a one-off charge.
func (e PaymentSucceeded) Subscription() (string, bool) { return optionalRef(e.SubscriptionRef) }

// PaymentSucceededBuilder builds a [PaymentSucceeded] around its header and payment reference.
type PaymentSucceededBuilder struct{ e PaymentSucceeded }

// NewPaymentSucceededBuilder starts the event.
func NewPaymentSucceededBuilder(header EventHeader, paymentRef string) *PaymentSucceededBuilder {
	return &PaymentSucceededBuilder{PaymentSucceeded{Header: header, PaymentRef: paymentRef}}
}

// MerchantReference sets the caller's own identifier.
func (b *PaymentSucceededBuilder) MerchantReference(v string) *PaymentSucceededBuilder {
	b.e.MerchantReference = v
	return b
}

// Amount sets what was charged.
func (b *PaymentSucceededBuilder) Amount(v Money) *PaymentSucceededBuilder { b.e.Amount = &v; return b }

// SubscriptionRef sets the subscription this cycle belongs to.
func (b *PaymentSucceededBuilder) SubscriptionRef(v string) *PaymentSucceededBuilder {
	b.e.SubscriptionRef = v
	return b
}

// Build validates and returns the event.
func (b *PaymentSucceededBuilder) Build() (PaymentSucceeded, error) { return b.e, b.e.Validate() }

// PaymentFailed means a charge did not go through: ONE attempt, not the end of the road.
//
// The distinction is why [DunningExhausted] exists as its own event. A first failed renewal arrives here
// carrying [StatusPastDue], and the provider will try again; cutting a subscriber off on it would revoke
// access from somebody whose card is about to be retried successfully. When the retries are finally done,
// DunningExhausted says so, and that one is terminal.
//
// SubscriptionStatus is the subscription's state AFTER this failure, and is empty when the payment was a one-off
// with no subscription behind it.
type PaymentFailed struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// PaymentRef is the provider's handle for the attempt; "" when it never got one.
	PaymentRef string
	// MerchantReference is the caller's own identifier, or "" when the provider echoed none.
	MerchantReference string
	// Amount is what was attempted, or nil.
	Amount *Money
	// SubscriptionRef is the subscription this cycle belongs to, or "" for a one-off charge.
	SubscriptionRef string
	// SubscriptionStatus is the subscription's state after this failure, or "" for a one-off charge.
	SubscriptionStatus SubscriptionStatus
	// DeclineCode is the provider's own code; branch on this, never on Reason.
	DeclineCode string
	// Reason is free text from the provider, for a human reading a log.
	Reason string
}

func (e PaymentFailed) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header.
func (e PaymentFailed) Validate() error { return requireHeader(e.Header) }

// Subscription is the subscription reference and whether there is one: present when this failure belongs to a
// subscription cycle.
func (e PaymentFailed) Subscription() (string, bool) { return optionalRef(e.SubscriptionRef) }

// PaymentFailedBuilder builds a [PaymentFailed] around its header.
type PaymentFailedBuilder struct{ e PaymentFailed }

// NewPaymentFailedBuilder starts the event.
func NewPaymentFailedBuilder(header EventHeader) *PaymentFailedBuilder {
	return &PaymentFailedBuilder{PaymentFailed{Header: header}}
}

// PaymentRef sets the provider's handle for the attempt.
func (b *PaymentFailedBuilder) PaymentRef(v string) *PaymentFailedBuilder {
	b.e.PaymentRef = v
	return b
}

// MerchantReference sets the caller's own identifier.
func (b *PaymentFailedBuilder) MerchantReference(v string) *PaymentFailedBuilder {
	b.e.MerchantReference = v
	return b
}

// Amount sets what was attempted.
func (b *PaymentFailedBuilder) Amount(v Money) *PaymentFailedBuilder { b.e.Amount = &v; return b }

// SubscriptionRef sets the subscription this cycle belongs to.
func (b *PaymentFailedBuilder) SubscriptionRef(v string) *PaymentFailedBuilder {
	b.e.SubscriptionRef = v
	return b
}

// SubscriptionStatus sets the subscription's state after this failure.
func (b *PaymentFailedBuilder) SubscriptionStatus(v SubscriptionStatus) *PaymentFailedBuilder {
	b.e.SubscriptionStatus = v
	return b
}

// DeclineCode sets the provider's own decline code.
func (b *PaymentFailedBuilder) DeclineCode(v string) *PaymentFailedBuilder {
	b.e.DeclineCode = v
	return b
}

// Reason sets the provider's free text.
func (b *PaymentFailedBuilder) Reason(v string) *PaymentFailedBuilder { b.e.Reason = v; return b }

// Build validates and returns the event.
func (b *PaymentFailedBuilder) Build() (PaymentFailed, error) { return b.e, b.e.Validate() }

// SubscriptionCreated means a subscription now exists. The first one of these is what turns a checkout into a
// recurring relationship.
//
// It does NOT mean money has moved. A subscription created into a trial arrives with [StatusTrialing] and
// nothing charged; one whose first payment has not landed yet arrives [StatusIncomplete]. Read Status
// rather than assuming the existence of the subscription implies a paid one: [PaymentSucceeded] says that.
//
// CurrentPeriodEnd is the date a licence gate writes down. It is zero only when the provider has not booked a
// first period yet, which goes with an INCOMPLETE status.
type SubscriptionCreated struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// SubscriptionRef is the provider's identifier for the subscription; never blank.
	SubscriptionRef string
	// Status is its state as of this event; required.
	Status SubscriptionStatus
	// Plan is the plan it is on, or the zero Plan when the provider named none.
	Plan Plan
	// Amount is the per-cycle price, or nil when the provider reported none.
	Amount *Money
	// CurrentPeriodEnd is when the current paid period ends, or zero before the first has booked.
	CurrentPeriodEnd time.Time
	// TrialEndsAt is when a trial ends, or zero when there is none.
	TrialEndsAt time.Time
	// CustomerRef is the provider's identifier for the subscriber, or "".
	CustomerRef string
	// MerchantReference is the caller's own identifier from the intent, or "" when none was echoed.
	MerchantReference string
}

func (e SubscriptionCreated) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header, a missing status and a blank subscription reference.
func (e SubscriptionCreated) Validate() error {
	return firstError(
		requireHeader(e.Header),
		requireStatusField(e.Status),
		requireText(e.SubscriptionRef, "subscriptionRef"),
	)
}

// SubscriptionCreatedBuilder builds a [SubscriptionCreated] around its header, reference and status.
type SubscriptionCreatedBuilder struct{ e SubscriptionCreated }

// NewSubscriptionCreatedBuilder starts the event.
func NewSubscriptionCreatedBuilder(header EventHeader, subscriptionRef string, status SubscriptionStatus) *SubscriptionCreatedBuilder {
	return &SubscriptionCreatedBuilder{SubscriptionCreated{Header: header, SubscriptionRef: subscriptionRef, Status: status}}
}

// Plan sets the plan the subscription is on.
func (b *SubscriptionCreatedBuilder) Plan(v Plan) *SubscriptionCreatedBuilder { b.e.Plan = v; return b }

// Amount sets the per-cycle price.
func (b *SubscriptionCreatedBuilder) Amount(v Money) *SubscriptionCreatedBuilder {
	b.e.Amount = &v
	return b
}

// CurrentPeriodEnd sets when the current paid period ends.
func (b *SubscriptionCreatedBuilder) CurrentPeriodEnd(v time.Time) *SubscriptionCreatedBuilder {
	b.e.CurrentPeriodEnd = v
	return b
}

// TrialEndsAt sets when a trial ends.
func (b *SubscriptionCreatedBuilder) TrialEndsAt(v time.Time) *SubscriptionCreatedBuilder {
	b.e.TrialEndsAt = v
	return b
}

// CustomerRef sets the provider's identifier for the subscriber.
func (b *SubscriptionCreatedBuilder) CustomerRef(v string) *SubscriptionCreatedBuilder {
	b.e.CustomerRef = v
	return b
}

// MerchantReference sets the caller's own identifier.
func (b *SubscriptionCreatedBuilder) MerchantReference(v string) *SubscriptionCreatedBuilder {
	b.e.MerchantReference = v
	return b
}

// Build validates and returns the event.
func (b *SubscriptionCreatedBuilder) Build() (SubscriptionCreated, error) { return b.e, b.e.Validate() }

// SubscriptionRenewed means a subscription rolled into a new paid period.
//
// The field that matters is CurrentPeriodEnd: it is the new expiry, and writing it down is the entire response
// to this event. A consumer that computes the next period itself ("add a month to the old one") drifts from the
// provider on every proration, retry, dunning recovery and month of unequal length, and the drift shows up as a
// licence that expires a day early.
//
// It pairs with a [PaymentSucceeded] carrying the same SubscriptionRef: this is the subscription fact, that is
// the money fact, and a provider may send either, both, or them in either order.
type SubscriptionRenewed struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// SubscriptionRef is the provider's identifier for the subscription; never blank.
	SubscriptionRef string
	// Status is its state as of this event, normally [StatusActive]; required.
	Status SubscriptionStatus
	// CurrentPeriodEnd is when the newly-paid period ends, the new expiry; required.
	CurrentPeriodEnd time.Time
	// Plan is the plan it renewed on, or the zero Plan when the provider named none.
	Plan Plan
	// Amount is what was charged for this cycle, or nil when the provider reported none.
	Amount *Money
	// PaymentRef is the provider's handle for the renewal payment, or "".
	PaymentRef string
}

func (e SubscriptionRenewed) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header, status or period end, and a blank subscription reference.
func (e SubscriptionRenewed) Validate() error {
	return firstError(
		requireHeader(e.Header),
		requireStatusField(e.Status),
		requireInstant(e.CurrentPeriodEnd, "currentPeriodEnd"),
		requireText(e.SubscriptionRef, "subscriptionRef"),
	)
}

// SubscriptionRenewedBuilder builds a [SubscriptionRenewed] around its required parts.
type SubscriptionRenewedBuilder struct{ e SubscriptionRenewed }

// NewSubscriptionRenewedBuilder starts the event.
func NewSubscriptionRenewedBuilder(header EventHeader, subscriptionRef string, status SubscriptionStatus, currentPeriodEnd time.Time) *SubscriptionRenewedBuilder {
	return &SubscriptionRenewedBuilder{SubscriptionRenewed{
		Header: header, SubscriptionRef: subscriptionRef, Status: status, CurrentPeriodEnd: currentPeriodEnd,
	}}
}

// Plan sets the plan it renewed on.
func (b *SubscriptionRenewedBuilder) Plan(v Plan) *SubscriptionRenewedBuilder { b.e.Plan = v; return b }

// Amount sets what was charged for this cycle.
func (b *SubscriptionRenewedBuilder) Amount(v Money) *SubscriptionRenewedBuilder {
	b.e.Amount = &v
	return b
}

// PaymentRef sets the provider's handle for the renewal payment.
func (b *SubscriptionRenewedBuilder) PaymentRef(v string) *SubscriptionRenewedBuilder {
	b.e.PaymentRef = v
	return b
}

// Build validates and returns the event.
func (b *SubscriptionRenewedBuilder) Build() (SubscriptionRenewed, error) { return b.e, b.e.Validate() }

// SubscriptionPlanChanged means a subscription moved from one plan to another.
//
// It deliberately carries no money. An upgrade's financial consequence is a proration credit, a charge, an
// adjusted next invoice, or nothing at all, decided by the provider under rules this SPI does not model, and a
// number on this event would be read as "what the customer was charged" whichever of those it actually was. The
// money arrives as its own [PaymentSucceeded]. What this event states is the entitlement change, which is the
// part a consumer must act on.
//
// Timing says whether the new plan is in force now or at the end of the paid period, and EffectiveAt gives the
// date. A downgrade is normally [TimingAtPeriodEnd]: applying it immediately would take away capability the
// subscriber has already paid for.
type SubscriptionPlanChanged struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// SubscriptionRef is the provider's identifier for the subscription; never blank.
	SubscriptionRef string
	// Status is its state as of this event; required.
	Status SubscriptionStatus
	// PreviousPlan is the plan it was on; required.
	PreviousPlan Plan
	// NewPlan is the plan it is moving to; required.
	NewPlan Plan
	// Timing says whether the change is in force now or at the end of the paid period; required.
	Timing EffectiveTiming
	// EffectiveAt is when the new plan takes hold; required.
	EffectiveAt time.Time
}

func (e SubscriptionPlanChanged) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header, status, either plan, timing or effective time, and a blank subscription
// reference. A plan is missing when it is the zero Plan.
func (e SubscriptionPlanChanged) Validate() error {
	return firstError(
		requireHeader(e.Header),
		requireStatusField(e.Status),
		requirePlan(e.PreviousPlan, "previousPlan"),
		requirePlan(e.NewPlan, "newPlan"),
		requireTimingField(e.Timing),
		requireInstant(e.EffectiveAt, "effectiveAt"),
		requireText(e.SubscriptionRef, "subscriptionRef"),
	)
}

// SubscriptionPlanChangedBuilder builds a [SubscriptionPlanChanged] around its header, reference and status.
type SubscriptionPlanChangedBuilder struct{ e SubscriptionPlanChanged }

// NewSubscriptionPlanChangedBuilder starts the event.
func NewSubscriptionPlanChangedBuilder(header EventHeader, subscriptionRef string, status SubscriptionStatus) *SubscriptionPlanChangedBuilder {
	return &SubscriptionPlanChangedBuilder{SubscriptionPlanChanged{Header: header, SubscriptionRef: subscriptionRef, Status: status}}
}

// From sets the plan the subscription was on.
func (b *SubscriptionPlanChangedBuilder) From(previousPlan Plan) *SubscriptionPlanChangedBuilder {
	b.e.PreviousPlan = previousPlan
	return b
}

// To sets the plan the subscription is moving to.
func (b *SubscriptionPlanChangedBuilder) To(newPlan Plan) *SubscriptionPlanChangedBuilder {
	b.e.NewPlan = newPlan
	return b
}

// Effective sets when the new plan takes hold, and whether that is now or at the end of the paid period.
func (b *SubscriptionPlanChangedBuilder) Effective(timing EffectiveTiming, effectiveAt time.Time) *SubscriptionPlanChangedBuilder {
	b.e.Timing = timing
	b.e.EffectiveAt = effectiveAt
	return b
}

// Build validates and returns the event.
func (b *SubscriptionPlanChangedBuilder) Build() (SubscriptionPlanChanged, error) {
	return b.e, b.e.Validate()
}

// SubscriptionCancelled means a subscription was cancelled, by the subscriber, the merchant or the provider.
//
// Do not revoke access on this event without reading Timing. That is the one mistake this event's shape exists
// to prevent. A cancellation [TimingAtPeriodEnd] leaves a subscriber owed everything they paid for up to
// EffectiveAt, and cutting them off on the day they clicked cancel takes back time they bought. A cancellation
// [TimingImmediate] owes nothing from now, which is what a provider sends when it ends a subscription for fraud,
// and treating THAT one as "at period end" keeps serving somebody who was cut off on purpose.
//
// Status is normally CANCELLED, but a provider that keeps a deferred cancellation ACTIVE until the date arrives
// reports it that way, and the adapter does not overwrite it. The status is what the provider says; the timing
// is what to act on.
type SubscriptionCancelled struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// SubscriptionRef is the provider's identifier for the subscription; never blank.
	SubscriptionRef string
	// Status is its state as of this event, as the provider reported it; required.
	Status SubscriptionStatus
	// Timing says whether it ends now or when the paid period runs out; required.
	Timing EffectiveTiming
	// EffectiveAt is when access actually ends, the date to write down; required.
	EffectiveAt time.Time
	// Reason is the provider's or subscriber's stated reason, or "".
	Reason string
}

func (e SubscriptionCancelled) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header, status, timing or effective time, and a blank subscription reference.
func (e SubscriptionCancelled) Validate() error {
	return firstError(
		requireHeader(e.Header),
		requireStatusField(e.Status),
		requireTimingField(e.Timing),
		requireInstant(e.EffectiveAt, "effectiveAt"),
		requireText(e.SubscriptionRef, "subscriptionRef"),
	)
}

// EndsAtPeriodEnd is true when the subscriber is still owed access until EffectiveAt.
func (e SubscriptionCancelled) EndsAtPeriodEnd() bool { return e.Timing == TimingAtPeriodEnd }

// SubscriptionCancelledBuilder builds a [SubscriptionCancelled] around its required parts.
type SubscriptionCancelledBuilder struct{ e SubscriptionCancelled }

// NewSubscriptionCancelledBuilder starts the event.
func NewSubscriptionCancelledBuilder(header EventHeader, subscriptionRef string, status SubscriptionStatus, timing EffectiveTiming, effectiveAt time.Time) *SubscriptionCancelledBuilder {
	return &SubscriptionCancelledBuilder{SubscriptionCancelled{
		Header: header, SubscriptionRef: subscriptionRef, Status: status, Timing: timing, EffectiveAt: effectiveAt,
	}}
}

// Reason sets the stated reason for the cancellation.
func (b *SubscriptionCancelledBuilder) Reason(v string) *SubscriptionCancelledBuilder {
	b.e.Reason = v
	return b
}

// Build validates and returns the event.
func (b *SubscriptionCancelledBuilder) Build() (SubscriptionCancelled, error) {
	return b.e, b.e.Validate()
}

// expiredStatus is what a [SubscriptionExpired] builder reports unless told otherwise.
const expiredStatus = StatusExpired

// SubscriptionExpired means a subscription reached the end of its term and did not renew.
//
// It is separate from [SubscriptionCancelled] because nobody decided it. A cancellation is somebody's choice,
// arrives ahead of the date, and may still be reversible; an expiry is the date arriving. The two also differ in
// what a consumer should offer next: win-back for the one, a renewal prompt for the other.
//
// Terminal for the entitlement: unlike [PaymentFailed], no retry is coming.
type SubscriptionExpired struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// SubscriptionRef is the provider's identifier for the subscription; never blank.
	SubscriptionRef string
	// Status is its state as of this event, normally EXPIRED; required.
	Status SubscriptionStatus
	// ExpiredAt is when the term ran out; required.
	ExpiredAt time.Time
}

func (e SubscriptionExpired) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header, status or expiry time, and a blank subscription reference.
func (e SubscriptionExpired) Validate() error {
	return firstError(
		requireHeader(e.Header),
		requireStatusField(e.Status),
		requireInstant(e.ExpiredAt, "expiredAt"),
		requireText(e.SubscriptionRef, "subscriptionRef"),
	)
}

// SubscriptionExpiredBuilder builds a [SubscriptionExpired] around its header, reference and expiry time.
type SubscriptionExpiredBuilder struct{ e SubscriptionExpired }

// NewSubscriptionExpiredBuilder starts the event, with the status defaulting to EXPIRED.
func NewSubscriptionExpiredBuilder(header EventHeader, subscriptionRef string, expiredAt time.Time) *SubscriptionExpiredBuilder {
	return &SubscriptionExpiredBuilder{SubscriptionExpired{
		Header: header, SubscriptionRef: subscriptionRef, Status: expiredStatus, ExpiredAt: expiredAt,
	}}
}

// Status overrides the EXPIRED default, for a provider that reports otherwise.
func (b *SubscriptionExpiredBuilder) Status(v SubscriptionStatus) *SubscriptionExpiredBuilder {
	b.e.Status = v
	return b
}

// Build validates and returns the event.
func (b *SubscriptionExpiredBuilder) Build() (SubscriptionExpired, error) { return b.e, b.e.Validate() }

// DunningExhausted means the provider has finished retrying a failed renewal and is not going to try again.
// Terminal.
//
// This is the event that separates "act" from "wait", and it is why [PaymentFailed] does not try to carry both.
// A subscriber whose card failed once will very often be charged successfully on the next attempt three days
// later; revoking their access in the meantime is a support ticket the provider was about to make unnecessary.
// When the retries are actually done, THIS arrives, and now revoking is correct.
//
// Status is what the provider left the subscription in, usually EXPIRED or CANCELLED, and providers differ on
// which. Both mean the same thing here: the money is not coming.
type DunningExhausted struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// SubscriptionRef is the provider's identifier for the subscription; never blank.
	SubscriptionRef string
	// Status is the state the provider left it in; required.
	Status SubscriptionStatus
	// Amount is what was never collected, or nil when the provider reported none.
	Amount *Money
	// Attempts is how many attempts were made, or nil when the provider did not say.
	Attempts *int
	// LastPaymentRef is the provider's handle for the final failed attempt, or "".
	LastPaymentRef string
	// Reason is free text from the provider, for a human reading a log.
	Reason string
}

func (e DunningExhausted) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header or status, and a blank subscription reference.
func (e DunningExhausted) Validate() error {
	return firstError(
		requireHeader(e.Header),
		requireStatusField(e.Status),
		requireText(e.SubscriptionRef, "subscriptionRef"),
	)
}

// DunningExhaustedBuilder builds a [DunningExhausted] around its header, reference and status.
type DunningExhaustedBuilder struct{ e DunningExhausted }

// NewDunningExhaustedBuilder starts the event.
func NewDunningExhaustedBuilder(header EventHeader, subscriptionRef string, status SubscriptionStatus) *DunningExhaustedBuilder {
	return &DunningExhaustedBuilder{DunningExhausted{Header: header, SubscriptionRef: subscriptionRef, Status: status}}
}

// Amount sets what was never collected.
func (b *DunningExhaustedBuilder) Amount(v Money) *DunningExhaustedBuilder { b.e.Amount = &v; return b }

// Attempts sets how many attempts were made.
func (b *DunningExhaustedBuilder) Attempts(v int) *DunningExhaustedBuilder {
	b.e.Attempts = &v
	return b
}

// LastPaymentRef sets the provider's handle for the final failed attempt.
func (b *DunningExhaustedBuilder) LastPaymentRef(v string) *DunningExhaustedBuilder {
	b.e.LastPaymentRef = v
	return b
}

// Reason sets the provider's free text.
func (b *DunningExhaustedBuilder) Reason(v string) *DunningExhaustedBuilder { b.e.Reason = v; return b }

// Build validates and returns the event.
func (b *DunningExhaustedBuilder) Build() (DunningExhausted, error) { return b.e, b.e.Validate() }

// TrialStarted means a free trial began. Access is owed; no money has moved.
//
// It is optional in practice: a provider that reports a trial only through [SubscriptionCreated] with a status
// of [StatusTrialing] never emits this, and a consumer that handles the status correctly needs nothing
// more. It is modelled because a provider that DOES send a distinct trial event would otherwise be forced into
// [UnknownEvent], which is a worse answer than a small struct.
type TrialStarted struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// SubscriptionRef is the provider's identifier for the subscription; never blank.
	SubscriptionRef string
	// TrialEndsAt is when the trial ends and billing begins; required.
	TrialEndsAt time.Time
	// Plan is the plan being trialled, or the zero Plan when the provider named none.
	Plan Plan
}

func (e TrialStarted) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header or trial end, and a blank subscription reference.
func (e TrialStarted) Validate() error {
	return firstError(
		requireHeader(e.Header),
		requireInstant(e.TrialEndsAt, "trialEndsAt"),
		requireText(e.SubscriptionRef, "subscriptionRef"),
	)
}

// TrialStartedBuilder builds a [TrialStarted] around its header, reference and trial end.
type TrialStartedBuilder struct{ e TrialStarted }

// NewTrialStartedBuilder starts the event.
func NewTrialStartedBuilder(header EventHeader, subscriptionRef string, trialEndsAt time.Time) *TrialStartedBuilder {
	return &TrialStartedBuilder{TrialStarted{Header: header, SubscriptionRef: subscriptionRef, TrialEndsAt: trialEndsAt}}
}

// Plan sets the plan being trialled.
func (b *TrialStartedBuilder) Plan(v Plan) *TrialStartedBuilder { b.e.Plan = v; return b }

// Build validates and returns the event.
func (b *TrialStartedBuilder) Build() (TrialStarted, error) { return b.e, b.e.Validate() }

// TrialEnding means a trial is about to end and the first real charge is coming.
//
// It is a warning, not a state change: nothing about the subscription has moved, and a consumer that acts on it
// at all acts by telling the subscriber. Several jurisdictions require exactly that notice before a trial
// converts, which is the reason this is modelled rather than dropped as noise.
//
// TrialEndsAt is the date to put in the message. Amount is what will be charged, where the provider said so.
type TrialEnding struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// SubscriptionRef is the provider's identifier for the subscription; never blank.
	SubscriptionRef string
	// TrialEndsAt is when the trial ends and billing begins; required.
	TrialEndsAt time.Time
	// Amount is what will be charged then, or nil when the provider did not say.
	Amount *Money
}

func (e TrialEnding) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header or trial end, and a blank subscription reference.
func (e TrialEnding) Validate() error {
	return firstError(
		requireHeader(e.Header),
		requireInstant(e.TrialEndsAt, "trialEndsAt"),
		requireText(e.SubscriptionRef, "subscriptionRef"),
	)
}

// TrialEndingBuilder builds a [TrialEnding] around its header, reference and trial end.
type TrialEndingBuilder struct{ e TrialEnding }

// NewTrialEndingBuilder starts the event.
func NewTrialEndingBuilder(header EventHeader, subscriptionRef string, trialEndsAt time.Time) *TrialEndingBuilder {
	return &TrialEndingBuilder{TrialEnding{Header: header, SubscriptionRef: subscriptionRef, TrialEndsAt: trialEndsAt}}
}

// Amount sets what will be charged when the trial ends.
func (b *TrialEndingBuilder) Amount(v Money) *TrialEndingBuilder { b.e.Amount = &v; return b }

// Build validates and returns the event.
func (b *TrialEndingBuilder) Build() (TrialEnding, error) { return b.e, b.e.Validate() }

// Refunded means money went back to the buyer, and this time it has actually landed.
//
// It is distinct from [RefundReceipt], which is what the refund CALL returned: a receipt says the provider
// accepted the instruction, this says the movement completed. For a card scheme those can be days apart, and a
// refund can still fail in between. A ledger keys on this.
//
// It also arrives for refunds this library never asked for, such as one issued from the provider's own dashboard
// or automatically inside a dispute window, which is why RefundRef is the identity and not something a consumer
// is assumed to already hold.
type Refunded struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// RefundRef is the provider's handle for the refund; never blank.
	RefundRef string
	// PaymentRef is the payment it reverses, or "" when the provider did not name one.
	PaymentRef string
	// Amount is what went back, which for a partial refund is not the payment's amount; nil when unreported.
	Amount *Money
	// MerchantReference is the caller's own identifier for the original payment, or "".
	MerchantReference string
	// Reason is the stated reason, or "".
	Reason string
}

func (e Refunded) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header and a blank refund reference.
func (e Refunded) Validate() error {
	return firstError(requireHeader(e.Header), requireText(e.RefundRef, "refundRef"))
}

// RefundedBuilder builds a [Refunded] around its header and refund reference.
type RefundedBuilder struct{ e Refunded }

// NewRefundedBuilder starts the event.
func NewRefundedBuilder(header EventHeader, refundRef string) *RefundedBuilder {
	return &RefundedBuilder{Refunded{Header: header, RefundRef: refundRef}}
}

// PaymentRef sets the payment the refund reverses.
func (b *RefundedBuilder) PaymentRef(v string) *RefundedBuilder { b.e.PaymentRef = v; return b }

// Amount sets what went back.
func (b *RefundedBuilder) Amount(v Money) *RefundedBuilder { b.e.Amount = &v; return b }

// MerchantReference sets the caller's own identifier for the original payment.
func (b *RefundedBuilder) MerchantReference(v string) *RefundedBuilder {
	b.e.MerchantReference = v
	return b
}

// Reason sets the stated reason.
func (b *RefundedBuilder) Reason(v string) *RefundedBuilder { b.e.Reason = v; return b }

// Build validates and returns the event.
func (b *RefundedBuilder) Build() (Refunded, error) { return b.e, b.e.Validate() }

// ChargebackOpened means a buyer disputed a payment with their bank, and the money has been taken back pending
// the outcome.
//
// It is an AUDIT fact. It says nothing about the subscription's status and must not be turned into one: a
// chargeback can be reversed ([ChargebackReversed]), and a consumer that cancelled a subscription on this event
// has no clean way back. If the provider decides the subscription should end, it says so with a
// [SubscriptionCancelled]; act on that.
//
// It is also the one event nobody triggered from the merchant's side: it arrives days or months after the
// payment, initiated by the scheme, and the payment it names may be long since fulfilled.
type ChargebackOpened struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// PaymentRef is the payment being disputed; never blank.
	PaymentRef string
	// ChargebackRef is the provider's handle for the dispute itself, or "".
	ChargebackRef string
	// Amount is what was taken back, which need not be the payment's full amount; nil when unreported.
	Amount *Money
	// ReasonCode is the scheme's reason code; branch on this, never on Reason.
	ReasonCode string
	// Reason is free text, for a human reading a log.
	Reason string
	// MerchantReference is the caller's own identifier for the payment, or "".
	MerchantReference string
}

func (e ChargebackOpened) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header and a blank payment reference.
func (e ChargebackOpened) Validate() error {
	return firstError(requireHeader(e.Header), requireText(e.PaymentRef, "paymentRef"))
}

// ChargebackOpenedBuilder builds a [ChargebackOpened] around its header and payment reference.
type ChargebackOpenedBuilder struct{ e ChargebackOpened }

// NewChargebackOpenedBuilder starts the event.
func NewChargebackOpenedBuilder(header EventHeader, paymentRef string) *ChargebackOpenedBuilder {
	return &ChargebackOpenedBuilder{ChargebackOpened{Header: header, PaymentRef: paymentRef}}
}

// ChargebackRef sets the provider's handle for the dispute.
func (b *ChargebackOpenedBuilder) ChargebackRef(v string) *ChargebackOpenedBuilder {
	b.e.ChargebackRef = v
	return b
}

// Amount sets what was taken back.
func (b *ChargebackOpenedBuilder) Amount(v Money) *ChargebackOpenedBuilder { b.e.Amount = &v; return b }

// ReasonCode sets the scheme's reason code.
func (b *ChargebackOpenedBuilder) ReasonCode(v string) *ChargebackOpenedBuilder {
	b.e.ReasonCode = v
	return b
}

// Reason sets the free-text reason.
func (b *ChargebackOpenedBuilder) Reason(v string) *ChargebackOpenedBuilder { b.e.Reason = v; return b }

// MerchantReference sets the caller's own identifier for the payment.
func (b *ChargebackOpenedBuilder) MerchantReference(v string) *ChargebackOpenedBuilder {
	b.e.MerchantReference = v
	return b
}

// Build validates and returns the event.
func (b *ChargebackOpenedBuilder) Build() (ChargebackOpened, error) { return b.e, b.e.Validate() }

// ChargebackReversed means a dispute was decided in the merchant's favour and the money came back.
//
// It is the other half of [ChargebackOpened], and the reason that one must not be acted on as a state change.
// Both are audit facts; between them the money left and returned, and a consumer's ledger is the only place that
// difference belongs.
//
// It may arrive without this library ever having seen the corresponding ChargebackOpened: a dispute opened
// before an integration went live, or an event lost while an endpoint was down. Handle it on its own terms
// rather than assuming a prior record exists.
type ChargebackReversed struct {
	// Header is the identity, timing and acknowledgement.
	Header EventHeader
	// PaymentRef is the payment the dispute was about; never blank.
	PaymentRef string
	// ChargebackRef is the provider's handle for the dispute being reversed, or "".
	ChargebackRef string
	// Amount is what came back, or nil when unreported.
	Amount *Money
	// Reason is free text, for a human reading a log.
	Reason string
	// MerchantReference is the caller's own identifier for the payment, or "".
	MerchantReference string
}

func (e ChargebackReversed) eventHeader() EventHeader { return e.Header }

// Validate refuses a missing header and a blank payment reference.
func (e ChargebackReversed) Validate() error {
	return firstError(requireHeader(e.Header), requireText(e.PaymentRef, "paymentRef"))
}

// ChargebackReversedBuilder builds a [ChargebackReversed] around its header and payment reference.
type ChargebackReversedBuilder struct{ e ChargebackReversed }

// NewChargebackReversedBuilder starts the event.
func NewChargebackReversedBuilder(header EventHeader, paymentRef string) *ChargebackReversedBuilder {
	return &ChargebackReversedBuilder{ChargebackReversed{Header: header, PaymentRef: paymentRef}}
}

// ChargebackRef sets the provider's handle for the dispute being reversed.
func (b *ChargebackReversedBuilder) ChargebackRef(v string) *ChargebackReversedBuilder {
	b.e.ChargebackRef = v
	return b
}

// Amount sets what came back.
func (b *ChargebackReversedBuilder) Amount(v Money) *ChargebackReversedBuilder {
	b.e.Amount = &v
	return b
}

// Reason sets the free-text reason.
func (b *ChargebackReversedBuilder) Reason(v string) *ChargebackReversedBuilder {
	b.e.Reason = v
	return b
}

// MerchantReference sets the caller's own identifier for the payment.
func (b *ChargebackReversedBuilder) MerchantReference(v string) *ChargebackReversedBuilder {
	b.e.MerchantReference = v
	return b
}

// Build validates and returns the event.
func (b *ChargebackReversedBuilder) Build() (ChargebackReversed, error) { return b.e, b.e.Validate() }
