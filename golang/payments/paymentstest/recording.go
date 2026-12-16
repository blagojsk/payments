// Package paymentstest is the test double for [payments.Provider]: a provider that answers what a test told it to
// and remembers what it was asked.
package paymentstest

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/blagojsk/payments/golang/payments"
)

// DefaultID is the default [Recording.ID], distinctive enough that it is obvious in a log if one escapes a test.
const DefaultID = "recording"

// Cancellation is one recorded [Recording.CancelSubscription] call.
type Cancellation struct {
	SubscriptionRef string
	AtPeriodEnd     bool
}

// ErrNotCalled is returned by [Recording.LastCheckout] and [Recording.LastRefund] when the method they report on
// has not been called: a test double that quietly returned a zero value would let a test pass for a reason nobody
// intended.
var ErrNotCalled = errors.New("has not been called")

// Recording is a [payments.Provider] that answers what a test told it to and remembers what it was asked.
//
// It lives in its own package, importable by the consumers of this SPI, because the alternative in a consumer's
// suite is a hand-rolled fake, and a fake lets a test assert against a checkout result no real adapter could
// produce: an intent with no amount, a [payments.RedirectTarget] with a blank URL, a snapshot with no status.
// Build the values you script with the same constructors an adapter uses (they refuse what could not exist) and
// the double hands back exactly what it was given. It does not re-validate scripted values.
//
// # Unscripted calls fail loudly
//
// Asking for something nothing was scripted for returns an error wrapping [payments.ErrNothingScripted] that names
// the method and the Will method to call, never a zero value and never a plausible default. The call is still
// logged first, so a test can see what was asked.
//
// # Refusals are scriptable too
//
// The WillFail methods queue an error in the same order the results are queued, so a suite can prove its own
// handling of a decline, a timeout with an unknown outcome, or an unverifiable webhook without a gateway anywhere
// near it: most of what a payments consumer's error handling is for, and the part hardest to exercise against a
// real provider.
//
// # Misuse panics
//
// Scripting a nil [payments.Event] or a nil error panics. That is a bug in the test rather than a condition to
// handle, the Go form of Java's NullPointerException on "a scripted answer must not be null".
//
// Safe for concurrent use: one mutex guards the queues and the logs, so a consumer can point a parallel suite at
// one instance. Every list a method returns is a copy.
type Recording struct {
	id           string
	capabilities map[payments.Capability]bool

	mu sync.Mutex

	checkoutScript  script[payments.RedirectTarget]
	webhookScript   script[payments.Event]
	reconcileScript script[payments.SubscriptionSnapshot]
	cancelScript    script[payments.SubscriptionSnapshot]
	refundScript    script[payments.RefundReceipt]

	checkouts     []payments.PaymentIntent
	webhooks      []payments.InboundWebhook
	reconciles    []string
	cancellations []Cancellation
	refunds       []payments.RefundRequest
}

var _ payments.Provider = (*Recording)(nil)

// NewRecording is a provider declaring every capability under [DefaultID], scripted with nothing yet.
func NewRecording() *Recording { return NewBuilder().Build() }

// ID is the identifier this double was built with.
func (r *Recording) ID() string { return r.id }

// Capabilities is the declared set, in declaration order. Each call returns a new slice.
func (r *Recording) Capabilities() []payments.Capability {
	out := make([]payments.Capability, 0, len(r.capabilities))
	for _, capability := range payments.AllCapabilities() {
		if r.capabilities[capability] {
			out = append(out, capability)
		}
	}
	return out
}

// StartCheckout logs the intent and answers with the next scripted checkout. It needs
// [payments.CapabilityHostedCheckout], and [payments.CapabilityRecurringCheckout] as well when the intent is
// recurring; a refusal is not logged, because nothing was asked of the provider.
func (r *Recording) StartCheckout(intent payments.PaymentIntent) (payments.RedirectTarget, error) {
	if err := r.require(payments.CapabilityHostedCheckout); err != nil {
		return payments.RedirectTarget{}, err
	}
	if intent.IsRecurring() {
		if err := r.require(payments.CapabilityRecurringCheckout); err != nil {
			return payments.RedirectTarget{}, err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checkouts = append(r.checkouts, cloneIntent(intent))
	return next(r.id, &r.checkoutScript, "StartCheckout", "WillReturnCheckout")
}

// HandleWebhook logs the webhook and answers with the next scripted event. It needs no capability and, being a
// double, verifies nothing: script [payments.WebhookVerificationError] with [Recording.WillFailWebhook] to
// exercise the unverifiable path.
func (r *Recording) HandleWebhook(webhook payments.InboundWebhook) (payments.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.webhooks = append(r.webhooks, webhook)
	return next(r.id, &r.webhookScript, "HandleWebhook", "WillReturnEvent")
}

// Reconcile logs the reference and answers with the next scripted snapshot. It needs
// [payments.CapabilityReconcile].
func (r *Recording) Reconcile(subscriptionRef string) (payments.SubscriptionSnapshot, error) {
	if err := r.require(payments.CapabilityReconcile); err != nil {
		return payments.SubscriptionSnapshot{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reconciles = append(r.reconciles, subscriptionRef)
	return next(r.id, &r.reconcileScript, "Reconcile", "WillReturnSnapshot")
}

// CancelSubscription logs the call and answers with the next scripted cancellation. It needs
// [payments.CapabilitySubscriptions], and [payments.CapabilityCancelAtPeriodEnd] as well when atPeriodEnd.
func (r *Recording) CancelSubscription(subscriptionRef string, atPeriodEnd bool) (payments.SubscriptionSnapshot, error) {
	if err := r.require(payments.CapabilitySubscriptions); err != nil {
		return payments.SubscriptionSnapshot{}, err
	}
	if atPeriodEnd {
		if err := r.require(payments.CapabilityCancelAtPeriodEnd); err != nil {
			return payments.SubscriptionSnapshot{}, err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancellations = append(r.cancellations, Cancellation{SubscriptionRef: subscriptionRef, AtPeriodEnd: atPeriodEnd})
	return next(r.id, &r.cancelScript, "CancelSubscription", "WillReturnCancellation")
}

// Refund logs the request and answers with the next scripted receipt. It needs [payments.CapabilityRefund].
func (r *Recording) Refund(request payments.RefundRequest) (payments.RefundReceipt, error) {
	if err := r.require(payments.CapabilityRefund); err != nil {
		return payments.RefundReceipt{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refunds = append(r.refunds, cloneRefund(request))
	return next(r.id, &r.refundScript, "Refund", "WillReturnRefund")
}

// WillReturnCheckout queues one answer for the next [Recording.StartCheckout].
func (r *Recording) WillReturnCheckout(target payments.RedirectTarget) *Recording {
	return queue(r, &r.checkoutScript, target, nil)
}

// WillReturnEvent queues one answer for the next [Recording.HandleWebhook]. It panics on a nil event.
func (r *Recording) WillReturnEvent(event payments.Event) *Recording {
	if event == nil {
		panic("paymentstest: WillReturnEvent: a scripted answer must not be nil")
	}
	return queue(r, &r.webhookScript, event, nil)
}

// WillReturnSnapshot queues one answer for the next [Recording.Reconcile].
func (r *Recording) WillReturnSnapshot(snapshot payments.SubscriptionSnapshot) *Recording {
	return queue(r, &r.reconcileScript, snapshot, nil)
}

// WillReturnCancellation queues one answer for the next [Recording.CancelSubscription].
func (r *Recording) WillReturnCancellation(snapshot payments.SubscriptionSnapshot) *Recording {
	return queue(r, &r.cancelScript, snapshot, nil)
}

// WillReturnRefund queues one answer for the next [Recording.Refund].
func (r *Recording) WillReturnRefund(receipt payments.RefundReceipt) *Recording {
	return queue(r, &r.refundScript, receipt, nil)
}

// WillFailCheckout queues err, in the same FIFO order as the results, for the next [Recording.StartCheckout]. It
// panics on a nil error.
func (r *Recording) WillFailCheckout(err error) *Recording {
	mustFail("WillFailCheckout", err)
	return queue(r, &r.checkoutScript, payments.RedirectTarget{}, err)
}

// WillFailWebhook queues err for the next [Recording.HandleWebhook]. It panics on a nil error.
func (r *Recording) WillFailWebhook(err error) *Recording {
	mustFail("WillFailWebhook", err)
	return queue(r, &r.webhookScript, nil, err)
}

// WillFailReconcile queues err for the next [Recording.Reconcile]. It panics on a nil error.
func (r *Recording) WillFailReconcile(err error) *Recording {
	mustFail("WillFailReconcile", err)
	return queue(r, &r.reconcileScript, payments.SubscriptionSnapshot{}, err)
}

// WillFailCancellation queues err for the next [Recording.CancelSubscription]. It panics on a nil error.
func (r *Recording) WillFailCancellation(err error) *Recording {
	mustFail("WillFailCancellation", err)
	return queue(r, &r.cancelScript, payments.SubscriptionSnapshot{}, err)
}

// WillFailRefund queues err for the next [Recording.Refund]. It panics on a nil error.
func (r *Recording) WillFailRefund(err error) *Recording {
	mustFail("WillFailRefund", err)
	return queue(r, &r.refundScript, payments.RefundReceipt{}, err)
}

// Checkouts is every [Recording.StartCheckout] argument, in order. The result is a copy.
func (r *Recording) Checkouts() []payments.PaymentIntent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]payments.PaymentIntent, len(r.checkouts))
	for i, intent := range r.checkouts {
		out[i] = cloneIntent(intent)
	}
	return out
}

// Webhooks is every [Recording.HandleWebhook] argument, in order. The result is a copy.
func (r *Recording) Webhooks() []payments.InboundWebhook {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]payments.InboundWebhook{}, r.webhooks...)
}

// Reconciles is every [Recording.Reconcile] argument, in order. The result is a copy.
func (r *Recording) Reconciles() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.reconciles...)
}

// Cancellations is every [Recording.CancelSubscription] call, in order. The result is a copy.
func (r *Recording) Cancellations() []Cancellation {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Cancellation{}, r.cancellations...)
}

// Refunds is every [Recording.Refund] argument, in order. The result is a copy.
func (r *Recording) Refunds() []payments.RefundRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]payments.RefundRequest, len(r.refunds))
	for i, request := range r.refunds {
		out[i] = cloneRefund(request)
	}
	return out
}

// LastCheckout is the most recent checkout intent, or an error wrapping [ErrNotCalled] when there is none.
func (r *Recording) LastCheckout() (payments.PaymentIntent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.checkouts) == 0 {
		return payments.PaymentIntent{}, fmt.Errorf("%s.StartCheckout(): %w", r.id, ErrNotCalled)
	}
	return cloneIntent(r.checkouts[len(r.checkouts)-1]), nil
}

// LastRefund is the most recent refund request, or an error wrapping [ErrNotCalled] when there is none.
func (r *Recording) LastRefund() (payments.RefundRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.refunds) == 0 {
		return payments.RefundRequest{}, fmt.Errorf("%s.Refund(): %w", r.id, ErrNotCalled)
	}
	return cloneRefund(r.refunds[len(r.refunds)-1]), nil
}

// ResetCalls forgets every recorded call, keeping whatever is still scripted.
func (r *Recording) ResetCalls() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checkouts, r.webhooks, r.reconciles, r.cancellations, r.refunds = nil, nil, nil, nil, nil
}

// ScriptExhausted is true when every queued answer has been handed out: what a test asserts at the end.
func (r *Recording) ScriptExhausted() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.checkoutScript.empty() && r.webhookScript.empty() && r.reconcileScript.empty() &&
		r.cancelScript.empty() && r.refundScript.empty()
}

func (r *Recording) require(capability payments.Capability) error {
	if !r.capabilities[capability] {
		return payments.NewUnsupportedCapabilityError(r.id, capability)
	}
	return nil
}

// script is one FIFO queue of answers, each a result or a failure.
type script[T any] struct{ items []scripted[T] }

type scripted[T any] struct {
	value T
	err   error
}

func (s *script[T]) empty() bool { return len(s.items) == 0 }

// queue appends one answer under the lock and returns r for chaining.
func queue[T any](r *Recording, s *script[T], value T, err error) *Recording {
	r.mu.Lock()
	defer r.mu.Unlock()
	s.items = append(s.items, scripted[T]{value: value, err: err})
	return r
}

// next hands out the oldest answer, or a nothing-scripted error naming the method and the Will method to call.
// The caller holds the lock.
func next[T any](id string, s *script[T], method, scriptMethod string) (T, error) {
	var zero T
	if s.empty() {
		return zero, &nothingScripted{message: fmt.Sprintf(
			"%s.%s() was called with nothing scripted — queue one with %s(…)", id, method, scriptMethod)}
	}
	answer := s.items[0]
	s.items[0] = scripted[T]{}
	s.items = s.items[1:]
	if answer.err != nil {
		return zero, answer.err
	}
	return answer.value, nil
}

func mustFail(method string, err error) {
	if err == nil {
		panic("paymentstest: " + method + ": a scripted failure must not be nil")
	}
}

// nothingScripted is the error for a call with an empty script. It matches [payments.ErrNothingScripted].
type nothingScripted struct{ message string }

func (e *nothingScripted) Error() string { return e.message }

// Is reports whether target is [payments.ErrNothingScripted].
func (e *nothingScripted) Is(target error) bool { return target == payments.ErrNothingScripted }

// cloneIntent copies everything an intent holds by reference, so that a caller changing its own intent afterwards
// cannot rewrite the log.
func cloneIntent(i payments.PaymentIntent) payments.PaymentIntent {
	if i.Amount != nil {
		amount := *i.Amount
		i.Amount = &amount
	}
	if i.Recurrence != nil {
		recurrence := *i.Recurrence
		if recurrence.TrialDays != nil {
			days := *recurrence.TrialDays
			recurrence.TrialDays = &days
		}
		i.Recurrence = &recurrence
	}
	if i.Customer != nil {
		customer := *i.Customer
		i.Customer = &customer
	}
	i.Metadata = maps.Clone(i.Metadata)
	return i
}

func cloneRefund(request payments.RefundRequest) payments.RefundRequest {
	if request.Amount != nil {
		amount := *request.Amount
		request.Amount = &amount
	}
	return request
}

// Builder configures the identity and the capability set; everything else is scripted on the instance.
type Builder struct {
	id           string
	capabilities map[payments.Capability]bool
}

// NewBuilder starts a builder declaring every capability under [DefaultID].
func NewBuilder() *Builder {
	b := &Builder{id: DefaultID}
	return b.Without()
}

// ID sets the provider id. It panics on an empty id.
func (b *Builder) ID(id string) *Builder {
	if id == "" {
		panic("paymentstest: ID: id must not be empty")
	}
	b.id = id
	return b
}

// Capabilities declares exactly these, replacing the default of every capability. With no arguments the provider
// declares none. It panics on a capability this package does not define.
func (b *Builder) Capabilities(capabilities ...payments.Capability) *Builder {
	b.capabilities = make(map[payments.Capability]bool, len(capabilities))
	for _, capability := range capabilities {
		mustKnow(capability)
		b.capabilities[capability] = true
	}
	return b
}

// Without declares everything except these: the shape of "prove my code handles a provider that cannot refund".
// It panics on a capability this package does not define.
func (b *Builder) Without(capabilities ...payments.Capability) *Builder {
	for _, capability := range capabilities {
		mustKnow(capability)
	}
	b.capabilities = make(map[payments.Capability]bool)
	for _, capability := range payments.AllCapabilities() {
		if !slices.Contains(capabilities, capability) {
			b.capabilities[capability] = true
		}
	}
	return b
}

// Build returns a provider scripted with nothing yet. Later changes to the builder do not reach it.
func (b *Builder) Build() *Recording {
	return &Recording{id: b.id, capabilities: maps.Clone(b.capabilities)}
}

func mustKnow(capability payments.Capability) {
	if !slices.Contains(payments.AllCapabilities(), capability) {
		panic(fmt.Sprintf("paymentstest: unknown capability %q", string(capability)))
	}
}
