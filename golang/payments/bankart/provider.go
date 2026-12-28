package bankart

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

// ID is the id of the Bankart provider.
const ID = "bankart"

// capabilities is what the Bankart adapter declares.
//
// [payments.CapabilityCancelAtPeriodEnd] is absent because nothing in the API can express it. cancelSchedule takes
// an empty body (no flag, no date, no field anywhere asking for the end of the paid period) and pausing is not the
// same thing, since a paused schedule resumes rather than ending. Declaring it would mean CancelSubscription(ref,
// true) cancelling immediately and reporting success, which takes away access somebody has paid for.
//
// [payments.CapabilityPlanChange] IS declared: updateSchedule changes a live schedule's amount, currency and
// cadence without cancelling and recreating it, which is exactly what the capability names. Two caveats a consumer
// should read first: Bankart has no plan catalogue, so the "plan" being changed is the schedule's own price and
// cadence rather than a named product; and the SPI has no plan-change method, so the operation is reached through
// [Client.UpdateSchedule], and no [payments.SubscriptionPlanChanged] can ever arrive by webhook to confirm it.
var capabilities = []payments.Capability{
	payments.CapabilityHostedCheckout,
	payments.CapabilityRecurringCheckout,
	payments.CapabilityWebhookSignature,
	payments.CapabilityRefund,
	payments.CapabilitySubscriptions,
	payments.CapabilityPlanChange,
	payments.CapabilityReconcile,
	payments.CapabilityTokenization,
}

// dateTimeZone is the API's DateTimeZone: 2026-04-14T01:00:00+00:00, offset always spelled out.
const dateTimeZone = "2006-01-02T15:04:05-07:00"

// PaymentProvider is Bankart as a [payments.Provider].
//
// An adapter over [Client] rather than a replacement for it. Preauthorize, capture, void, payout, incremental
// authorization, options and the four schedule operations the SPI has no vocabulary for stay on the client, and a
// caller who has chosen Bankart deliberately reaches for them there.
//
// # What Bankart cannot say
//
// There is no schedule notification. TransactionType has no SCHEDULE value, and the gateway defines exactly one
// callback shape for everything. A recurring charge therefore arrives as an ordinary DEBIT callback whose
// scheduleData happens to be populated, and there is no discriminator anywhere in it for "the schedule was paused"
// against "the schedule was cancelled" against "a renewal failed": only the schedule's status as it stands now,
// which is the same field whatever caused the callback.
//
// What follows from that, precisely:
//
//   - [payments.SubscriptionExpired], [payments.DunningExhausted], [payments.TrialStarted], [payments.TrialEnding]
//     and [payments.SubscriptionPlanChanged] are NEVER produced from a webhook. Bankart has no trial concept, no
//     dunning counter, no expiry distinct from cancellation, and no callback that reports an updateSchedule.
//   - A schedule that has been PAUSED has no event of its own in this SPI, so it arrives as an
//     [payments.UnknownEvent] rather than as a cancellation: pausing is reversible and
//     [payments.SubscriptionCancelled] is not.
//   - [payments.CheckoutCompleted] is produced only for a completed hosted REGISTER. A debit carries no flag saying
//     whether it was paid on the hosted page or server-to-server, so a hosted checkout's own completion arrives as
//     [payments.PaymentSucceeded]; match it on MerchantReference.
//   - The first charge of a debit-with-register schedule is indistinguishable from a renewal, and so is reported as
//     [payments.SubscriptionRenewed]. Only a REGISTER callback carrying scheduleData can be told apart, and that one
//     is [payments.SubscriptionCreated].
//   - A PREAUTHORIZE or INCREMENTAL-AUTHORIZATION callback has reserved funds and settled nothing. The SPI has no
//     "authorized, not captured" event, so it arrives as an [payments.UnknownEvent] rather than as a
//     [payments.PaymentSucceeded] a consumer would grant access on.
//
// Reconcile is the answer to all of it. GET /schedule/{apiKey}/{scheduleId}/get states the schedule's status
// outright, and polling it is how a licence gate stays correct without a callback that says what happened.
//
// # Status mapping
//
//	ACTIVE                               -> StatusActive
//	PAUSED                               -> StatusPaused
//	CANCELLED                            -> StatusCancelled
//	ERROR                                -> StatusPastDue
//	CREATE-PENDING                       -> StatusIncomplete
//	NON-EXISTING, anything unrecognised  -> StatusUnknown
//
// ERROR is the one that took a decision. It is not UNKNOWN: that value is reserved for a status the SPI does not
// model, and telling a consumer "act on nothing" about a status Bankart named would hide a real and actionable
// state. It is not CANCELLED or EXPIRED either, which would revoke access over something the gateway has not called
// terminal: the schedule still exists and can be updated. PAST_DUE is the only value that says billing is failing
// while the subscription is alive, and leaves the access decision where it belongs.
//
// Safe for concurrent use; build one and share it.
//
// The SPI methods take no context, so each call runs under a background context bounded by [Config.Timeout]. A
// caller who needs cancellation reaches below the SPI to [Client].
type PaymentProvider struct {
	client   *Client
	verifier *NotificationVerifier
	clock    Clock
}

var _ payments.Provider = (*PaymentProvider)(nil)

// NewPaymentProvider adapts client, verifying webhooks with verifier, on the wall clock.
func NewPaymentProvider(client *Client, verifier *NotificationVerifier) (*PaymentProvider, error) {
	return NewPaymentProviderWithClock(client, verifier, SystemClock)
}

// NewPaymentProviderWithClock is [NewPaymentProvider] with the clock substituted, which tests do.
func NewPaymentProviderWithClock(client *Client, verifier *NotificationVerifier, clock Clock) (*PaymentProvider, error) {
	if client == nil {
		return nil, payments.InvalidArgument("client", "client must not be null")
	}
	if verifier == nil {
		return nil, payments.InvalidArgument("verifier", "verifier must not be null")
	}
	if clock == nil {
		return nil, payments.InvalidArgument("clock", "clock must not be null")
	}
	return &PaymentProvider{client: client, verifier: verifier, clock: clock}, nil
}

// ID is "bankart".
func (p *PaymentProvider) ID() string { return ID }

// Capabilities is what the adapter declares; a fresh copy each call.
func (p *PaymentProvider) Capabilities() []payments.Capability {
	out := make([]payments.Capability, len(capabilities))
	copy(out, capabilities)
	return out
}

// ---------------------------------------------------------------- checkout

// StartCheckout starts a hosted debit, attaching a schedule when the intent is recurring.
func (p *PaymentProvider) StartCheckout(intent payments.PaymentIntent) (payments.RedirectTarget, error) {
	if err := intent.Validate(); err != nil {
		return payments.RedirectTarget{}, err
	}
	var request PaymentRequest
	var err error
	if intent.IsRecurring() {
		request, err = recurring(intent)
	} else {
		if intent.Amount == nil {
			return payments.RedirectTarget{}, refusal("Bankart has no plan catalogue, so a checkout must name its own amount; " +
				"this intent carried only planRef \"" + intent.PlanRef + "\".")
		}
		request, err = oneOff(intent).Build()
	}
	if err != nil {
		return payments.RedirectTarget{}, err
	}
	response, err := settled("a REDIRECT for a hosted checkout", TransactionResponse.IsRedirect,
		func() (TransactionResponse, error) { return p.client.Debit(context.Background(), request) })
	if err != nil {
		return payments.RedirectTarget{}, err
	}
	redirect, err := translating(func() (RedirectResult, error) { return toRedirect(response) })
	if err != nil {
		return payments.RedirectTarget{}, err
	}
	return payments.NewRedirectTarget(redirect.RedirectURL, redirect.IsIframe(), "", redirect.UUID)
}

// oneOff is the debit both kinds of checkout share. The caller has already established that the intent names an
// amount.
func oneOff(intent payments.PaymentIntent) *PaymentRequestBuilder {
	amount := intent.Amount
	builder := NewPaymentRequestBuilder(intent.MerchantReference, amount.Amount, amount.Currency).
		RedirectURLs(intent.SuccessURL, intent.CancelURL, intent.ErrorURL, intent.CallbackURL).
		Description(intent.Description)
	if intent.Customer != nil {
		builder.Customer(customer(*intent.Customer))
	}
	if len(intent.Metadata) > 0 {
		builder.ExtraData(intent.Metadata)
	}
	return builder
}

// customer maps the SPI's five customer fields onto Bankart's twenty-nine.
//
// Two of them do not fit and are handled rather than dropped silently:
//
//   - The SPI holds one Name because providers disagree on splitting it; Bankart wants firstName and lastName
//     separately, and feeds both to the 3-D Secure frictionless check. It is split on the LAST space, which is a
//     guess: it is right for "Ана Петровска" and wrong for a compound surname. A caller who needs the split to be
//     right builds a [PaymentRequest] with Bankart's own [Customer] directly.
//   - VATNumber has no field anywhere in Bankart's customer object (not NationalID, which is a personal identifier
//     rather than a business one), so it is dropped. Sending it as something it is not would be worse than losing
//     it.
func customer(c payments.Customer) Customer {
	out := Customer{Identification: c.Reference, Email: c.Email, BillingCountry: c.CountryCode}
	name := strings.TrimSpace(c.Name)
	if c.Name != "" {
		if split := strings.LastIndex(name, " "); split < 0 {
			out.FirstName = c.Name
		} else {
			out.FirstName = name[:split]
			out.LastName = name[split+1:]
		}
	}
	return out
}

func recurring(intent payments.PaymentIntent) (PaymentRequest, error) {
	recurrence := intent.Recurrence
	if recurrence == nil {
		return PaymentRequest{}, refusal("Bankart has no plan catalogue: a subscription is a schedule attached to a registered " +
			"instrument, so a recurring checkout needs a Recurrence (periodLength + unit). " +
			"planRef \"" + intent.PlanRef + "\" names nothing this gateway knows.")
	}
	if recurrence.TrialDays != nil {
		return PaymentRequest{}, refusal("Bankart's schedule has no trial: it can defer the first charge with startDateTime, but " +
			"nothing distinguishes a deferred charge from a free trial, and a consumer gating " +
			"access on TRIALING would be acting on a state the gateway never reports.")
	}
	amount := intent.Amount
	if amount == nil {
		return PaymentRequest{}, refusal("A Bankart schedule requires its own amount and currency; this recurring intent carried " +
			"neither, only planRef \"" + intent.PlanRef + "\".")
	}
	unit, ok := periodUnit(recurrence.Unit)
	if !ok {
		return PaymentRequest{}, refusal("Bankart has no schedule period unit for \"" + string(recurrence.Unit) + "\"")
	}
	length := recurrence.PeriodLength
	schedule := Schedule{
		Amount:       amount.Amount,
		Currency:     amount.Currency,
		PeriodLength: &length,
		PeriodUnit:   unit,
		CallbackURL:  intent.CallbackURL,
	}
	if !recurrence.StartAt.IsZero() {
		schedule.StartDateTime = recurrence.StartAt.UTC().Format(dateTimeZone)
	}
	return oneOff(intent).
		// WithRegister is what stores the instrument; without it the schedule has nothing to charge on the second
		// cycle, and the gateway would accept the request regardless.
		WithRegister(true).
		// The scheme rules make this load-bearing rather than informational: the first charge of a series must be
		// declared INITIAL or the series that follows attracts declines.
		TransactionIndicator(IndicatorInitial).
		Schedule(schedule).
		Build()
}

func periodUnit(unit payments.PeriodUnit) (SchedulePeriodUnit, bool) {
	switch unit {
	case payments.PeriodDay:
		return PeriodUnitDay, true
	case payments.PeriodWeek:
		return PeriodUnitWeek, true
	case payments.PeriodMonth:
		return PeriodUnitMonth, true
	case payments.PeriodYear:
		return PeriodUnitYear, true
	}
	return "", false
}

func refusal(message string) error {
	return &payments.ProviderError{Message: message, Provider: ID}
}

// ---------------------------------------------------------------- webhooks

// HandleWebhook verifies an inbound notification and maps it to one event. Verification happens first; an
// unauthenticated request is a [*payments.WebhookVerificationError] naming the component that failed.
func (p *PaymentProvider) HandleWebhook(webhook payments.InboundWebhook) (payments.Event, error) {
	signature, ok := webhook.Header(SignatureHeader)
	if !ok || strings.TrimSpace(signature) == "" {
		return nil, refuseWebhook("Notification carried no "+SignatureHeader+" header", "missing-signature-header")
	}
	// X-Date first: the docs give it precedence over Date precisely because a proxy may rewrite Date, and the
	// signature covers whichever string the gateway put in the header it signed.
	date, ok := webhook.Header("X-Date")
	if !ok {
		date, _ = webhook.Header("Date")
	}
	if strings.TrimSpace(date) == "" {
		return nil, refuseWebhook("Notification carried no Date or X-Date header", "missing-date-header")
	}
	contentType, _ := webhook.Header("Content-Type")

	signed, err := signing.NewSignedRequest(webhook.Method(), webhook.Body(), contentType, date, webhook.RequestURI())
	if err != nil {
		return nil, err
	}
	notification, err := p.verifier.VerifyAndParse(signed, signature)
	if err != nil {
		var sigErr *SignatureError
		if errors.As(err, &sigErr) {
			return nil, refuseWebhook(sigErr.Message, reasonFor(sigErr))
		}
		// A body that authenticated but could not be read: still nothing bankart-shaped may escape the SPI.
		return nil, &payments.ProviderError{Message: err.Error(), Provider: ID, Cause: err}
	}
	header, err := p.header(notification, date, webhook.BodyString())
	if err != nil {
		return nil, err
	}
	return toEvent(notification, header)
}

func (p *PaymentProvider) header(n Notification, date, rawPayload string) (payments.EventHeader, error) {
	return payments.NewHeaderBuilder(eventID(n), ID, p.occurredAt(date)).
		Acknowledgement(NotificationAcknowledgement).
		RawPayload(rawPayload).
		Build()
}

// eventID is the gateway's uuid, which is stable across the retry schedule and is what makes a redelivery
// deduplicable. A callback without one, which the documented shape does not produce, but a body is only as good as
// what arrived, falls back to <transactionType>:<merchantTransactionId>, still stable across redeliveries of the
// same event because both halves are fixed at the transaction, not at the delivery.
func eventID(n Notification) string {
	if strings.TrimSpace(n.UUID) != "" {
		return n.UUID
	}
	kind := TypeUnknown
	if n.TransactionType != "" {
		kind = n.TransactionType
	}
	return string(kind) + ":" + n.MerchantTransactionID
}

// occurredAt is the signed Date, which is when the gateway sent this delivery. Bankart puts no timestamp in the
// notification body at all, so there is nothing closer to when the event happened; a redelivery therefore carries a
// later OccurredAt than the original, and the event id rather than ordering is what dedupes it.
func (p *PaymentProvider) occurredAt(date string) time.Time {
	if t, ok := ParseHeaderDate(date); ok {
		return t
	}
	return p.clock.Now()
}

// ---------------------------------------------------------------- event mapping

func toEvent(n Notification, header payments.EventHeader) (payments.Event, error) {
	amount := money(n.Amount, n.Currency)

	// Every typed event in this SPI is built around a provider reference, and Bankart's is the uuid. The documented
	// callback shape always carries one; a body that does not is still a verified fact, but there is nothing to hang
	// a payment or a refund on.
	if strings.TrimSpace(n.UUID) == "" {
		return payments.NewUnknownEvent(header, describe(n))
	}
	switch n.TransactionType {
	case TypeChargeback:
		return chargeback(n, header, amount)
	case TypeChargebackReversal:
		return chargebackReversal(n, header, amount)
	case TypeRefund:
		b := payments.NewRefundedBuilder(header, n.UUID).
			PaymentRef(n.MerchantTransactionID).
			MerchantReference(n.MerchantTransactionID).
			Reason(n.Message)
		if amount != nil {
			b.Amount(*amount)
		}
		return b.Build()
	}
	if n.IsScheduled() {
		return subscriptionEvent(n, header, amount)
	}
	if n.IsError() {
		return failure(n, header, amount, "", "")
	}
	if n.IsSuccess() {
		return success(n, header, amount)
	}
	// PENDING, and anything whose result did not parse: a verified fact we cannot interpret is still a fact, and the
	// SPI has nowhere else to put one.
	return payments.NewUnknownEvent(header, describe(n))
}

func success(n Notification, header payments.EventHeader, amount *payments.Money) (payments.Event, error) {
	if n.TransactionType == TypeRegister {
		b := payments.NewCheckoutCompletedBuilder(header, n.UUID).
			MerchantReference(n.MerchantTransactionID).
			PaymentRef(n.UUID)
		if amount != nil {
			b.Amount(*amount)
		}
		return b.Build()
	}
	// PaymentSucceeded means money moved, so only the two transaction types that move it qualify. A preauthorize or
	// an incremental authorization has reserved funds and settled nothing, and this SPI has no event for
	// "authorized, not captured": a consumer that granted access on one would be giving away the product before the
	// capture. An unreadable type gets the same treatment: never claim a charge landed without knowing what kind of
	// transaction it was.
	if n.TransactionType == TypeDebit || n.TransactionType == TypeCapture {
		b := payments.NewPaymentSucceededBuilder(header, n.UUID).MerchantReference(n.MerchantTransactionID)
		if amount != nil {
			b.Amount(*amount)
		}
		return b.Build()
	}
	return payments.NewUnknownEvent(header, describe(n))
}

func subscriptionEvent(n Notification, header payments.EventHeader, amount *payments.Money) (payments.Event, error) {
	schedule := n.ScheduleData
	subscriptionRef := schedule.ScheduleID
	status := SubscriptionStatus(schedule.ScheduleStatus)

	switch schedule.ScheduleStatus {
	case ScheduleCancelled:
		return payments.NewSubscriptionCancelledBuilder(header, subscriptionRef, status, payments.TimingImmediate, header.OccurredAt).
			Reason(n.Message).
			Build()
	case SchedulePaused:
		// A pause is reversible and this SPI has no event for it. SubscriptionCancelled would be wrong in the
		// direction that matters: a consumer would revoke access permanently for a subscription the merchant
		// intends to resume.
		return payments.NewUnknownEvent(header, "schedule-paused")
	}
	if n.IsError() {
		return failure(n, header, amount, subscriptionRef, status)
	}
	if !n.IsSuccess() {
		return payments.NewUnknownEvent(header, describe(n))
	}
	if n.TransactionType == TypeRegister {
		b := payments.NewSubscriptionCreatedBuilder(header, subscriptionRef, status).
			CurrentPeriodEnd(parseDateTimeZone(schedule.ScheduledAt)).
			MerchantReference(n.MerchantTransactionID)
		if amount != nil {
			b.Amount(*amount)
		}
		return b.Build()
	}
	nextCharge := parseDateTimeZone(schedule.ScheduledAt)
	if nextCharge.IsZero() {
		// SubscriptionRenewed exists to tell a licence gate how long access is owed for, and without scheduledAt
		// there is no answer. The money still moved, so it is reported as the payment it was, carrying the
		// subscription it belongs to.
		b := payments.NewPaymentSucceededBuilder(header, n.UUID).
			MerchantReference(n.MerchantTransactionID).
			SubscriptionRef(subscriptionRef)
		if amount != nil {
			b.Amount(*amount)
		}
		return b.Build()
	}
	b := payments.NewSubscriptionRenewedBuilder(header, subscriptionRef, status, nextCharge).PaymentRef(n.UUID)
	if amount != nil {
		b.Amount(*amount)
	}
	return b.Build()
}

func failure(n Notification, header payments.EventHeader, amount *payments.Money, subscriptionRef string, status payments.SubscriptionStatus) (payments.Event, error) {
	b := payments.NewPaymentFailedBuilder(header).
		PaymentRef(n.UUID).
		MerchantReference(n.MerchantTransactionID).
		SubscriptionRef(subscriptionRef).
		SubscriptionStatus(status).
		Reason(n.Message)
	if amount != nil {
		b.Amount(*amount)
	}
	// The gateway's consolidated code, never the adapter's: the docs reserve the right to reword messages, and
	// adapterCode has thousands of values across acquirers.
	if n.Code != nil {
		b.DeclineCode(strconv.Itoa(*n.Code))
	}
	return b.Build()
}

func chargeback(n Notification, header payments.EventHeader, amount *payments.Money) (payments.Event, error) {
	data := n.ChargebackData
	paymentRef, reason, merchantReference := n.UUID, n.Message, n.MerchantTransactionID
	if data != nil {
		paymentRef, amount = data.OriginalUUID, money(data.Amount, data.Currency)
		reason, merchantReference = data.Reason, data.OriginalMerchantTransactionID
	}
	b := payments.NewChargebackOpenedBuilder(header, paymentRef).
		ChargebackRef(n.UUID).Reason(reason).MerchantReference(merchantReference)
	if amount != nil {
		b.Amount(*amount)
	}
	return b.Build()
}

func chargebackReversal(n Notification, header payments.EventHeader, amount *payments.Money) (payments.Event, error) {
	data := n.ChargebackReversalData
	paymentRef, chargebackRef, reason, merchantReference := n.UUID, n.UUID, n.Message, n.MerchantTransactionID
	if data != nil {
		paymentRef, chargebackRef, amount = data.OriginalUUID, data.ChargebackUUID, money(data.Amount, data.Currency)
		reason, merchantReference = data.Reason, data.OriginalMerchantTransactionID
	}
	b := payments.NewChargebackReversedBuilder(header, paymentRef).
		ChargebackRef(chargebackRef).Reason(reason).MerchantReference(merchantReference)
	if amount != nil {
		b.Amount(*amount)
	}
	return b.Build()
}

func describe(n Notification) string {
	result, kind := "UNKNOWN", string(TypeUnknown)
	if n.Result != "" {
		result = string(n.Result)
	}
	if n.TransactionType != "" {
		kind = string(n.TransactionType)
	}
	return result + ":" + kind
}

// ---------------------------------------------------------------- subscriptions

// Reconcile reads the schedule and maps its status. A refused read carries the schedule error code.
func (p *PaymentProvider) Reconcile(subscriptionRef string) (payments.SubscriptionSnapshot, error) {
	if err := payments.RequireText(subscriptionRef, "subscriptionRef"); err != nil {
		return payments.SubscriptionSnapshot{}, err
	}
	response, err := translating(func() (ScheduleResponse, error) {
		return p.client.ShowSchedule(context.Background(), subscriptionRef)
	})
	if err != nil {
		return payments.SubscriptionSnapshot{}, err
	}
	if err := raiseIfRefused(response, "Could not read schedule "+subscriptionRef); err != nil {
		return payments.SubscriptionSnapshot{}, err
	}
	return p.snapshot(subscriptionRef, response, time.Time{})
}

// CancelSubscription ends the schedule at once. Deferring to the end of the paid period is not expressible in the
// API, so atPeriodEnd is refused as an unsupported capability rather than cancelling immediately and reporting
// success.
func (p *PaymentProvider) CancelSubscription(subscriptionRef string, atPeriodEnd bool) (payments.SubscriptionSnapshot, error) {
	if err := payments.RequireText(subscriptionRef, "subscriptionRef"); err != nil {
		return payments.SubscriptionSnapshot{}, err
	}
	if atPeriodEnd {
		return payments.SubscriptionSnapshot{}, payments.NewUnsupportedCapabilityError(ID, payments.CapabilityCancelAtPeriodEnd)
	}
	response, err := translating(func() (ScheduleResponse, error) {
		return p.client.CancelSchedule(context.Background(), subscriptionRef)
	})
	if err != nil {
		return payments.SubscriptionSnapshot{}, err
	}
	if err := raiseIfRefused(response, "Could not cancel schedule "+subscriptionRef); err != nil {
		return payments.SubscriptionSnapshot{}, err
	}
	// A Bankart cancellation is in force the moment the gateway accepts it; there is no scheduled form, so the
	// effective date is now rather than anything the response carries.
	return p.snapshot(subscriptionRef, response, p.clock.Now())
}

// SubscriptionStatus maps a schedule status to the SPI's. See the type documentation for the reasoning.
func SubscriptionStatus(status ScheduleStatus) payments.SubscriptionStatus {
	switch status {
	case ScheduleActive:
		return payments.StatusActive
	case SchedulePaused:
		return payments.StatusPaused
	case ScheduleCancelled:
		return payments.StatusCancelled
	case ScheduleError:
		return payments.StatusPastDue
	case ScheduleCreatePending:
		return payments.StatusIncomplete
	default:
		return payments.StatusUnknown
	}
}

func (p *PaymentProvider) snapshot(subscriptionRef string, response ScheduleResponse, cancelledAt time.Time) (payments.SubscriptionSnapshot, error) {
	registration, _ := response.Registration()
	return payments.NewSnapshotBuilder(subscriptionRef, SubscriptionStatus(response.NewStatus), p.clock.Now()).
		// The paid period runs until the next charge is due, which is what scheduledAt names. Pause and cancel
		// answer without one, and the field is then legitimately absent.
		CurrentPeriodEnd(parseDateTimeZone(response.ScheduledAt)).
		CustomerRef(registration).
		EffectiveCancelDate(cancelledAt).
		Build()
}

func raiseIfRefused(response ScheduleResponse, message string) error {
	if !response.IsError() {
		return nil
	}
	reason := "no reason given"
	if response.ErrorMessage != "" {
		reason = response.ErrorMessage
	}
	code := ""
	if response.ErrorCode != nil {
		code = strconv.Itoa(*response.ErrorCode)
	}
	return &payments.ProviderError{Message: message + ": " + reason, Provider: ID, Code: code}
}

// ---------------------------------------------------------------- refunds

// Refund refunds a payment. Bankart's refund declares merchantTransactionId, amount and currency all required, so
// neither a full refund nor an unreferenced one can be expressed; refusing by name beats inventing a total the
// gateway would then disagree with after a reconciliation restatement.
func (p *PaymentProvider) Refund(request payments.RefundRequest) (payments.RefundReceipt, error) {
	if err := request.Validate(); err != nil {
		return payments.RefundReceipt{}, err
	}
	if request.IsFull() {
		return payments.RefundReceipt{}, refusal("Bankart cannot refund \"everything\": its refund requires an explicit amount and currency. " +
			"Read the charged amount back with StatusByUUID and refund that.")
	}
	if strings.TrimSpace(request.MerchantReference) == "" {
		return payments.RefundReceipt{}, refusal("Bankart requires a merchantTransactionId on a refund; it is also the idempotency handle " +
			"that stops a retry paying the buyer back twice.")
	}
	amount := *request.Amount
	refund, err := NewRefundRequest(request.MerchantReference, request.PaymentRef, amount.Amount, amount.Currency)
	if err != nil {
		return payments.RefundReceipt{}, err
	}
	response, err := settled("a FINISHED or PENDING refund with a uuid", isRefund,
		func() (TransactionResponse, error) { return p.client.Refund(context.Background(), refund) })
	if err != nil {
		return payments.RefundReceipt{}, err
	}
	return payments.NewRefundReceipt(response.UUID, request.PaymentRef, amount, response.ReturnType == ReturnPending, p.clock.Now())
}

// ---------------------------------------------------------------- translation

func isRefund(r TransactionResponse) bool {
	return (r.ReturnType == ReturnFinished || r.ReturnType == ReturnPending) && strings.TrimSpace(r.UUID) != ""
}

// settled returns the answer the operation promises. Only returnType ERROR is a decline; any other answer leaves the
// outcome unknown, because a transaction the gateway did not call failed may have moved money.
func settled(
	expected string, promised func(TransactionResponse) bool, call func() (TransactionResponse, error),
) (TransactionResponse, error) {
	response, err := translating(func() (TransactionResponse, error) {
		r, err := call()
		if err == nil && r.ReturnType == ReturnError {
			return r, NewTransactionFailedError(r)
		}
		return r, err
	})
	if err != nil || response.Success && promised(response) {
		return response, err
	}
	message := fmt.Sprintf("Expected %s but the gateway answered %s (uuid %q, success %t)",
		expected, response.ReturnType, response.UUID, response.Success)
	return TransactionResponse{}, &payments.ProviderError{
		Message: message, Provider: ID, OutcomeUnknown: true, Cause: &Error{Message: message},
	}
}

// translating is where everything Bankart-shaped stops.
//
// A [*TransportError], and an [*APIError] whose OutcomeUnknown is set, become an OutcomeUnknown provider error: the
// payment may already have gone through, and a caller that retried it would charge the buyer twice. An error that is
// not Bankart's own (a request the library refused to build) passes through untouched, as the Java
// IllegalArgumentException did.
func translating[T any](call func() (T, error)) (T, error) {
	value, err := call()
	if err == nil {
		return value, nil
	}
	var zero T
	var transport *TransportError
	var failed *TransactionFailedError
	var api *APIError
	switch {
	case errors.As(err, &transport):
		return zero, &payments.ProviderError{Message: transport.Message, Provider: ID, OutcomeUnknown: true, Cause: err}
	case errors.As(err, &failed):
		code := ""
		if first, ok := failed.FirstError(); ok {
			code = strconv.Itoa(first.ErrorCode)
		}
		return zero, &payments.DeclinedError{Message: failed.Error(), Provider: ID, DeclineCode: code}
	case errors.As(err, &api) && api.OutcomeUnknown:
		code := ""
		if api.ErrorCode != 0 {
			code = strconv.Itoa(api.ErrorCode)
		}
		return zero, &payments.ProviderError{Message: api.Message, Provider: ID, Code: code, OutcomeUnknown: true, Cause: err}
	case errors.As(err, &api):
		return zero, &payments.ProviderError{Message: api.Message, Provider: ID, Code: strconv.Itoa(api.ErrorCode), Cause: err}
	case errors.Is(err, ErrBankart):
		return zero, &payments.ProviderError{Message: err.Error(), Provider: ID, Cause: err}
	}
	return zero, err
}

func refuseWebhook(message, reason string) error {
	return &payments.WebhookVerificationError{Message: message, Provider: ID, Reason: reason}
}

// reasonFor classifies a [*SignatureError], which carries a message and nothing structured, while
// WebhookVerificationError.Reason exists to name the component an operator can act on. Classifying on the message
// is the only bridge, and the messages it produces are all from the verifier in this same package.
func reasonFor(e *SignatureError) string {
	switch {
	case strings.Contains(e.Message, "did not match"):
		return "signature-mismatch"
	case strings.Contains(e.Message, "unparseable"):
		return "date-unparseable"
	case strings.Contains(e.Message, "window"):
		return "date-outside-window"
	}
	return "signature-rejected"
}

func money(amount *payments.Decimal, currency string) *payments.Money {
	if amount == nil || currency == "" {
		return nil
	}
	m, err := payments.NewMoney(*amount, currency)
	if err != nil {
		return nil
	}
	return &m
}

// parseDateTimeZone is zero for an absent or unrecognisable timestamp: a wrong period end is worse than none.
func parseDateTimeZone(value string) time.Time {
	if strings.TrimSpace(value) == "" {
		return time.Time{}
	}
	t, err := time.Parse(dateTimeZone, value)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}
