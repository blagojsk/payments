package paymentstest_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/paymentstest"
)

var now = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

func tenEuro(t *testing.T) payments.Money {
	t.Helper()
	money, err := payments.MoneyOf("10", "EUR")
	if err != nil {
		t.Fatalf("building the amount: %v", err)
	}
	return money
}

func oneOffIntent(t *testing.T, merchantReference string) payments.PaymentIntent {
	t.Helper()
	intent, err := payments.NewIntentBuilder(merchantReference).Amount(tenEuro(t)).Build()
	if err != nil {
		t.Fatalf("building the intent: %v", err)
	}
	return intent
}

func recurringIntent(t *testing.T, merchantReference string) payments.PaymentIntent {
	t.Helper()
	intent, err := payments.NewIntentBuilder(merchantReference).PlanRef("plan-1").Build()
	if err != nil {
		t.Fatalf("building the intent: %v", err)
	}
	return intent
}

func redirectTarget(t *testing.T, checkoutRef string) payments.RedirectTarget {
	t.Helper()
	target, err := payments.RedirectTargetOf("https://pay.example/"+checkoutRef, checkoutRef)
	if err != nil {
		t.Fatalf("building the redirect target: %v", err)
	}
	return target
}

func snapshot(t *testing.T, subscriptionRef string) payments.SubscriptionSnapshot {
	t.Helper()
	built, err := payments.NewSnapshotBuilder(subscriptionRef, payments.StatusActive, now).Build()
	if err != nil {
		t.Fatalf("building the snapshot: %v", err)
	}
	return built
}

func webhook(t *testing.T) payments.InboundWebhook {
	t.Helper()
	built, err := payments.PostWebhook([]byte{}, "/webhook", map[string]string{})
	if err != nil {
		t.Fatalf("building the webhook: %v", err)
	}
	return built
}

func event(t *testing.T, eventID string) payments.Event {
	t.Helper()
	header, err := payments.NewHeaderBuilder(eventID, "recording", now).Build()
	if err != nil {
		t.Fatalf("building the header: %v", err)
	}
	unknown, err := payments.NewUnknownEvent(header, "invoice.paid")
	if err != nil {
		t.Fatalf("building the event: %v", err)
	}
	return unknown
}

func refundReceipt(t *testing.T, refundRef string) payments.RefundReceipt {
	t.Helper()
	receipt, err := payments.NewRefundReceipt(refundRef, "payment-1", payments.Money{}, false, now)
	if err != nil {
		t.Fatalf("building the receipt: %v", err)
	}
	return receipt
}

func fullRefund(t *testing.T, paymentRef string) payments.RefundRequest {
	t.Helper()
	request, err := payments.FullRefund(paymentRef)
	if err != nil {
		t.Fatalf("building the refund request: %v", err)
	}
	return request
}

func equal[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func noError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// nothingScripted fails unless err is the loud failure for an unscripted call: it matches ErrNothingScripted and
// names both the method called and the Will method that would have answered it.
func nothingScripted(t *testing.T, err error, method, scriptMethod string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error naming %s and %s, got none", method, scriptMethod)
	}
	if !errors.Is(err, payments.ErrNothingScripted) {
		t.Errorf("error %q does not match ErrNothingScripted", err)
	}
	for _, part := range []string{method, scriptMethod} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not name %q", err, part)
		}
	}
}

// unsupported fails unless err is an UnsupportedCapabilityError for capability.
func unsupported(t *testing.T, err error, capability payments.Capability) {
	t.Helper()
	var target *payments.UnsupportedCapabilityError
	if !errors.As(err, &target) {
		t.Fatalf("error %v is not an *UnsupportedCapabilityError", err)
	}
	equal(t, "Capability", target.Capability, capability)
	if !errors.Is(err, payments.ErrPayment) {
		t.Errorf("error %q does not match ErrPayment", err)
	}
}

func TestScripting(t *testing.T) {
	t.Run("scripted results are returned in FIFO order", func(t *testing.T) {
		provider := paymentstest.NewRecording().
			WillReturnCheckout(redirectTarget(t, "checkout-1")).
			WillReturnCheckout(redirectTarget(t, "checkout-2"))

		first, err := provider.StartCheckout(oneOffIntent(t, "order-1"))
		noError(t, err)
		second, err := provider.StartCheckout(oneOffIntent(t, "order-2"))
		noError(t, err)

		equal(t, "first CheckoutRef", first.CheckoutRef, "checkout-1")
		equal(t, "second CheckoutRef", second.CheckoutRef, "checkout-2")
	})

	t.Run("an unscripted StartCheckout names the method and the script call", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		_, err := provider.StartCheckout(oneOffIntent(t, "order-1"))
		nothingScripted(t, err, "StartCheckout", "WillReturnCheckout")
	})
	t.Run("an unscripted HandleWebhook names the method and the script call", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		got, err := provider.HandleWebhook(webhook(t))
		nothingScripted(t, err, "HandleWebhook", "WillReturnEvent")
		equal(t, "event is nil", got == nil, true)
	})
	t.Run("an unscripted Reconcile names the method and the script call", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		_, err := provider.Reconcile("sub-1")
		nothingScripted(t, err, "Reconcile", "WillReturnSnapshot")
	})
	t.Run("an unscripted CancelSubscription names the method and the script call", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		_, err := provider.CancelSubscription("sub-1", false)
		nothingScripted(t, err, "CancelSubscription", "WillReturnCancellation")
	})
	t.Run("an unscripted Refund names the method and the script call", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		_, err := provider.Refund(fullRefund(t, "payment-1"))
		nothingScripted(t, err, "Refund", "WillReturnRefund")
	})
	t.Run("an unscripted call is still logged", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		_, _ = provider.StartCheckout(oneOffIntent(t, "order-1"))
		equal(t, "checkouts logged", len(provider.Checkouts()), 1)
	})
	t.Run("running out of answers fails loudly rather than repeating the last one", func(t *testing.T) {
		provider := paymentstest.NewRecording().WillReturnCheckout(redirectTarget(t, "checkout-1"))
		_, err := provider.StartCheckout(oneOffIntent(t, "order-1"))
		noError(t, err)
		_, err = provider.StartCheckout(oneOffIntent(t, "order-2"))
		nothingScripted(t, err, "StartCheckout", "WillReturnCheckout")
	})

	t.Run("a scripted failure is returned rather than a result", func(t *testing.T) {
		failure := errors.New("gateway down")
		provider := paymentstest.NewRecording().WillFailCheckout(failure)

		got, err := provider.StartCheckout(oneOffIntent(t, "order-1"))

		equal(t, "the very error scripted", err == failure, true)
		equal(t, "result is the zero value", got, payments.RedirectTarget{})
	})
	t.Run("a scripted failure and a scripted result share one FIFO queue", func(t *testing.T) {
		failure := errors.New("declined")
		provider := paymentstest.NewRecording().
			WillFailRefund(failure).
			WillReturnRefund(refundReceipt(t, "refund-1"))

		_, err := provider.Refund(fullRefund(t, "payment-1"))
		equal(t, "first answer is the failure", err == failure, true)

		receipt, err := provider.Refund(fullRefund(t, "payment-1"))
		noError(t, err)
		equal(t, "second answer is the result", receipt.RefundRef, "refund-1")
	})
	t.Run("every operation has a failure to script", func(t *testing.T) {
		failure := &payments.ProviderError{Message: "timed out", Provider: "recording", OutcomeUnknown: true}
		provider := paymentstest.NewRecording().
			WillFailCheckout(failure).
			WillFailWebhook(failure).
			WillFailReconcile(failure).
			WillFailCancellation(failure).
			WillFailRefund(failure)

		_, err := provider.StartCheckout(oneOffIntent(t, "order-1"))
		equal(t, "StartCheckout", err == error(failure), true)
		_, err = provider.HandleWebhook(webhook(t))
		equal(t, "HandleWebhook", err == error(failure), true)
		_, err = provider.Reconcile("sub-1")
		equal(t, "Reconcile", err == error(failure), true)
		_, err = provider.CancelSubscription("sub-1", false)
		equal(t, "CancelSubscription", err == error(failure), true)
		_, err = provider.Refund(fullRefund(t, "payment-1"))
		equal(t, "Refund", err == error(failure), true)
		equal(t, "ScriptExhausted", provider.ScriptExhausted(), true)
	})
	t.Run("every operation returns what was scripted for it", func(t *testing.T) {
		provider := paymentstest.NewRecording().
			WillReturnCheckout(redirectTarget(t, "checkout-1")).
			WillReturnEvent(event(t, "evt-1")).
			WillReturnSnapshot(snapshot(t, "sub-1")).
			WillReturnCancellation(snapshot(t, "sub-2")).
			WillReturnRefund(refundReceipt(t, "refund-1"))

		target, err := provider.StartCheckout(oneOffIntent(t, "order-1"))
		noError(t, err)
		equal(t, "CheckoutRef", target.CheckoutRef, "checkout-1")

		got, err := provider.HandleWebhook(webhook(t))
		noError(t, err)
		equal(t, "EventID", payments.EventID(got), "evt-1")

		reconciled, err := provider.Reconcile("sub-1")
		noError(t, err)
		equal(t, "reconciled SubscriptionRef", reconciled.SubscriptionRef, "sub-1")

		cancelled, err := provider.CancelSubscription("sub-2", false)
		noError(t, err)
		equal(t, "cancelled SubscriptionRef", cancelled.SubscriptionRef, "sub-2")

		receipt, err := provider.Refund(fullRefund(t, "payment-1"))
		noError(t, err)
		equal(t, "RefundRef", receipt.RefundRef, "refund-1")
	})
	t.Run("the reconcile and cancellation scripts are separate queues", func(t *testing.T) {
		provider := paymentstest.NewRecording().WillReturnSnapshot(snapshot(t, "sub-1"))
		_, err := provider.CancelSubscription("sub-1", false)
		nothingScripted(t, err, "CancelSubscription", "WillReturnCancellation")
		equal(t, "the snapshot is still queued", provider.ScriptExhausted(), false)
	})

	t.Run("scripting a nil event panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("WillReturnEvent(nil) did not panic")
			}
		}()
		paymentstest.NewRecording().WillReturnEvent(nil)
	})
	t.Run("scripting a nil failure panics for every operation", func(t *testing.T) {
		scripts := map[string]func(*paymentstest.Recording){
			"WillFailCheckout":     func(r *paymentstest.Recording) { r.WillFailCheckout(nil) },
			"WillFailWebhook":      func(r *paymentstest.Recording) { r.WillFailWebhook(nil) },
			"WillFailReconcile":    func(r *paymentstest.Recording) { r.WillFailReconcile(nil) },
			"WillFailCancellation": func(r *paymentstest.Recording) { r.WillFailCancellation(nil) },
			"WillFailRefund":       func(r *paymentstest.Recording) { r.WillFailRefund(nil) },
		}
		for name, script := range scripts {
			func() {
				defer func() {
					recovered := recover()
					if recovered == nil {
						t.Errorf("%s(nil) did not panic", name)
						return
					}
					if message, ok := recovered.(string); !ok || !strings.Contains(message, name) {
						t.Errorf("%s(nil) panicked with %v, want a message naming the method", name, recovered)
					}
				}()
				script(paymentstest.NewRecording())
			}()
		}
	})
}

func TestCallLog(t *testing.T) {
	t.Run("calls are recorded in order", func(t *testing.T) {
		provider := paymentstest.NewRecording().
			WillReturnCheckout(redirectTarget(t, "checkout-1")).
			WillReturnCheckout(redirectTarget(t, "checkout-2"))

		_, _ = provider.StartCheckout(oneOffIntent(t, "order-1"))
		_, _ = provider.StartCheckout(oneOffIntent(t, "order-2"))

		var references []string
		for _, intent := range provider.Checkouts() {
			references = append(references, intent.MerchantReference)
		}
		if !slices.Equal(references, []string{"order-1", "order-2"}) {
			t.Errorf("merchant references = %v, want [order-1 order-2]", references)
		}
	})
	t.Run("every kind of call is recorded", func(t *testing.T) {
		provider := paymentstest.NewRecording().
			WillReturnEvent(event(t, "evt-1")).
			WillReturnSnapshot(snapshot(t, "sub-1")).
			WillReturnCancellation(snapshot(t, "sub-1"))
		hook := webhook(t)

		_, _ = provider.HandleWebhook(hook)
		_, _ = provider.Reconcile("sub-1")
		_, _ = provider.CancelSubscription("sub-1", true)

		equal(t, "webhooks logged", len(provider.Webhooks()), 1)
		equal(t, "the webhook itself", provider.Webhooks()[0].String(), hook.String())
		if got := provider.Reconciles(); !slices.Equal(got, []string{"sub-1"}) {
			t.Errorf("Reconciles() = %v, want [sub-1]", got)
		}
		equal(t, "cancellations logged", len(provider.Cancellations()), 1)
	})
	t.Run("LastCheckout returns the most recent one", func(t *testing.T) {
		provider := paymentstest.NewRecording().
			WillReturnCheckout(redirectTarget(t, "checkout-1")).
			WillReturnCheckout(redirectTarget(t, "checkout-2"))

		_, _ = provider.StartCheckout(oneOffIntent(t, "order-1"))
		_, _ = provider.StartCheckout(oneOffIntent(t, "order-2"))

		last, err := provider.LastCheckout()
		noError(t, err)
		equal(t, "MerchantReference", last.MerchantReference, "order-2")
	})
	t.Run("LastRefund returns the most recent one", func(t *testing.T) {
		provider := paymentstest.NewRecording().
			WillReturnRefund(refundReceipt(t, "refund-1")).
			WillReturnRefund(refundReceipt(t, "refund-2"))

		_, _ = provider.Refund(fullRefund(t, "payment-1"))
		_, _ = provider.Refund(fullRefund(t, "payment-2"))

		last, err := provider.LastRefund()
		noError(t, err)
		equal(t, "PaymentRef", last.PaymentRef, "payment-2")
	})
	t.Run("LastCheckout on a fresh double is an error rather than a zero value", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		_, err := provider.LastCheckout()
		if !errors.Is(err, paymentstest.ErrNotCalled) {
			t.Fatalf("error %v does not match ErrNotCalled", err)
		}
		equal(t, "names the method", strings.Contains(err.Error(), "StartCheckout"), true)
	})
	t.Run("LastRefund on a fresh double is an error rather than a zero value", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		_, err := provider.LastRefund()
		if !errors.Is(err, paymentstest.ErrNotCalled) {
			t.Fatalf("error %v does not match ErrNotCalled", err)
		}
		equal(t, "names the method", strings.Contains(err.Error(), "Refund"), true)
	})
	t.Run("ResetCalls clears the log but keeps the script", func(t *testing.T) {
		provider := paymentstest.NewRecording().
			WillReturnCheckout(redirectTarget(t, "checkout-1")).
			WillReturnCheckout(redirectTarget(t, "checkout-2")).
			WillReturnEvent(event(t, "evt-1")).
			WillReturnSnapshot(snapshot(t, "sub-1")).
			WillReturnCancellation(snapshot(t, "sub-1")).
			WillReturnRefund(refundReceipt(t, "refund-1"))

		_, _ = provider.StartCheckout(oneOffIntent(t, "order-1"))
		_, _ = provider.HandleWebhook(webhook(t))
		_, _ = provider.Reconcile("sub-1")
		_, _ = provider.CancelSubscription("sub-1", false)
		_, _ = provider.Refund(fullRefund(t, "payment-1"))
		provider.ResetCalls()

		equal(t, "checkouts", len(provider.Checkouts()), 0)
		equal(t, "webhooks", len(provider.Webhooks()), 0)
		equal(t, "reconciles", len(provider.Reconciles()), 0)
		equal(t, "cancellations", len(provider.Cancellations()), 0)
		equal(t, "refunds", len(provider.Refunds()), 0)
		_, err := provider.LastCheckout()
		equal(t, "LastCheckout errors again", errors.Is(err, paymentstest.ErrNotCalled), true)
		equal(t, "ScriptExhausted", provider.ScriptExhausted(), false)

		target, err := provider.StartCheckout(oneOffIntent(t, "order-2"))
		noError(t, err)
		equal(t, "CheckoutRef", target.CheckoutRef, "checkout-2")
	})
	t.Run("ScriptExhausted is true with nothing queued", func(t *testing.T) {
		equal(t, "ScriptExhausted", paymentstest.NewRecording().ScriptExhausted(), true)
	})
	t.Run("ScriptExhausted flips once the queued answer is handed out", func(t *testing.T) {
		provider := paymentstest.NewRecording().WillReturnCheckout(redirectTarget(t, "checkout-1"))

		equal(t, "before", provider.ScriptExhausted(), false)
		_, _ = provider.StartCheckout(oneOffIntent(t, "order-1"))
		equal(t, "after", provider.ScriptExhausted(), true)
	})
	t.Run("ScriptExhausted looks at every queue", func(t *testing.T) {
		for name, queued := range map[string]func(*paymentstest.Recording) *paymentstest.Recording{
			"checkout": func(r *paymentstest.Recording) *paymentstest.Recording {
				return r.WillReturnCheckout(redirectTarget(t, "c"))
			},
			"event":    func(r *paymentstest.Recording) *paymentstest.Recording { return r.WillReturnEvent(event(t, "e")) },
			"snapshot": func(r *paymentstest.Recording) *paymentstest.Recording { return r.WillReturnSnapshot(snapshot(t, "s")) },
			"cancellation": func(r *paymentstest.Recording) *paymentstest.Recording {
				return r.WillReturnCancellation(snapshot(t, "s"))
			},
			"refund": func(r *paymentstest.Recording) *paymentstest.Recording {
				return r.WillReturnRefund(refundReceipt(t, "r"))
			},
		} {
			equal(t, name+" queued", queued(paymentstest.NewRecording()).ScriptExhausted(), false)
		}
	})
	t.Run("cancellations record the subscription ref and the atPeriodEnd flag", func(t *testing.T) {
		provider := paymentstest.NewRecording().WillReturnCancellation(snapshot(t, "sub-1"))

		_, err := provider.CancelSubscription("sub-1", true)
		noError(t, err)

		got := provider.Cancellations()
		if !slices.Equal(got, []paymentstest.Cancellation{{SubscriptionRef: "sub-1", AtPeriodEnd: true}}) {
			t.Errorf("Cancellations() = %v, want [{sub-1 true}]", got)
		}
	})
	t.Run("a refused call is not logged", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Without(payments.CapabilityRefund).Build()
		_, err := provider.Refund(fullRefund(t, "payment-1"))
		unsupported(t, err, payments.CapabilityRefund)
		equal(t, "refunds logged", len(provider.Refunds()), 0)
	})

	t.Run("every recorded call list is a copy", func(t *testing.T) {
		provider := paymentstest.NewRecording().
			WillReturnCheckout(redirectTarget(t, "checkout-1")).
			WillReturnEvent(event(t, "evt-1")).
			WillReturnSnapshot(snapshot(t, "sub-1")).
			WillReturnCancellation(snapshot(t, "sub-1")).
			WillReturnRefund(refundReceipt(t, "refund-1"))

		_, _ = provider.StartCheckout(oneOffIntent(t, "order-1"))
		_, _ = provider.HandleWebhook(webhook(t))
		_, _ = provider.Reconcile("sub-1")
		_, _ = provider.CancelSubscription("sub-1", false)
		_, _ = provider.Refund(fullRefund(t, "payment-1"))

		checkouts := provider.Checkouts()
		checkouts[0].MerchantReference = "tampered"
		_ = append(checkouts[:0], oneOffIntent(t, "order-2"))
		webhooks := provider.Webhooks()
		webhooks[0] = payments.InboundWebhook{}
		_ = append(webhooks[:0], webhook(t))
		reconciles := provider.Reconciles()
		reconciles[0] = "tampered"
		cancellations := provider.Cancellations()
		cancellations[0] = paymentstest.Cancellation{SubscriptionRef: "tampered", AtPeriodEnd: true}
		refunds := provider.Refunds()
		refunds[0].PaymentRef = "tampered"

		equal(t, "checkout", provider.Checkouts()[0].MerchantReference, "order-1")
		equal(t, "reconcile", provider.Reconciles()[0], "sub-1")
		equal(t, "cancellation", provider.Cancellations()[0], paymentstest.Cancellation{SubscriptionRef: "sub-1"})
		equal(t, "refund", provider.Refunds()[0].PaymentRef, "payment-1")
		equal(t, "webhooks", len(provider.Webhooks()), 1)
		equal(t, "webhook method", provider.Webhooks()[0].Method(), "POST")
	})
	t.Run("an empty log is an empty list, not nil", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		equal(t, "Checkouts non-nil", provider.Checkouts() != nil, true)
		equal(t, "Webhooks non-nil", provider.Webhooks() != nil, true)
		equal(t, "Reconciles non-nil", provider.Reconciles() != nil, true)
		equal(t, "Cancellations non-nil", provider.Cancellations() != nil, true)
		equal(t, "Refunds non-nil", provider.Refunds() != nil, true)
	})
	t.Run("a logged intent is a snapshot of what was asked, whatever the caller does afterwards", func(t *testing.T) {
		provider := paymentstest.NewRecording().WillReturnCheckout(redirectTarget(t, "checkout-1"))
		metadata := map[string]string{"orderSource": "web"}
		intent, err := payments.NewIntentBuilder("order-1").Amount(tenEuro(t)).Metadata(metadata).Build()
		noError(t, err)

		_, err = provider.StartCheckout(intent)
		noError(t, err)
		intent.Metadata["orderSource"] = "mobile"
		intent.Amount.Currency = "USD"
		last, err := provider.LastCheckout()
		noError(t, err)
		last.Metadata["orderSource"] = "tampered"

		again, err := provider.LastCheckout()
		noError(t, err)
		equal(t, "metadata", again.Metadata["orderSource"], "web")
		equal(t, "amount currency", again.Amount.Currency, "EUR")
	})
}

func TestCapabilityGating(t *testing.T) {
	t.Run("Refund without the Refund capability refuses", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Without(payments.CapabilityRefund).Build()
		_, err := provider.Refund(fullRefund(t, "payment-1"))
		unsupported(t, err, payments.CapabilityRefund)
	})
	t.Run("StartCheckout without HostedCheckout refuses", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Without(payments.CapabilityHostedCheckout).Build()
		_, err := provider.StartCheckout(oneOffIntent(t, "order-1"))
		unsupported(t, err, payments.CapabilityHostedCheckout)
	})
	t.Run("StartCheckout without RecurringCheckout refuses only a recurring intent", func(t *testing.T) {
		provider := paymentstest.NewBuilder().
			Without(payments.CapabilityRecurringCheckout).
			Build().
			WillReturnCheckout(redirectTarget(t, "checkout-1"))

		_, err := provider.StartCheckout(recurringIntent(t, "order-1"))
		unsupported(t, err, payments.CapabilityRecurringCheckout)

		target, err := provider.StartCheckout(oneOffIntent(t, "order-2"))
		noError(t, err)
		equal(t, "CheckoutRef", target.CheckoutRef, "checkout-1")
	})
	t.Run("a recurrence-only intent also needs RecurringCheckout", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Without(payments.CapabilityRecurringCheckout).Build()
		intent, err := payments.NewIntentBuilder("order-1").Amount(tenEuro(t)).Recurrence(payments.Monthly()).Build()
		noError(t, err)
		_, err = provider.StartCheckout(intent)
		unsupported(t, err, payments.CapabilityRecurringCheckout)
	})
	t.Run("Reconcile without Reconcile refuses", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Without(payments.CapabilityReconcile).Build()
		_, err := provider.Reconcile("sub-1")
		unsupported(t, err, payments.CapabilityReconcile)
	})
	t.Run("CancelSubscription without Subscriptions refuses", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Without(payments.CapabilitySubscriptions).Build()
		_, err := provider.CancelSubscription("sub-1", false)
		unsupported(t, err, payments.CapabilitySubscriptions)
	})
	t.Run("CancelSubscription without CancelAtPeriodEnd refuses only when deferred", func(t *testing.T) {
		provider := paymentstest.NewBuilder().
			Without(payments.CapabilityCancelAtPeriodEnd).
			Build().
			WillReturnCancellation(snapshot(t, "sub-1"))

		got, err := provider.CancelSubscription("sub-1", false)
		noError(t, err)
		equal(t, "SubscriptionRef", got.SubscriptionRef, "sub-1")

		_, err = provider.CancelSubscription("sub-1", true)
		unsupported(t, err, payments.CapabilityCancelAtPeriodEnd)
	})
	t.Run("HandleWebhook needs no capability", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Capabilities().Build().WillReturnEvent(event(t, "evt-1"))
		got, err := provider.HandleWebhook(webhook(t))
		noError(t, err)
		equal(t, "EventID", payments.EventID(got), "evt-1")
	})
	t.Run("the refusal names the provider's id and matches the ErrPayment family", func(t *testing.T) {
		provider := paymentstest.NewBuilder().ID("custom-provider").Without(payments.CapabilityRefund).Build()
		_, err := provider.Refund(fullRefund(t, "payment-1"))
		unsupported(t, err, payments.CapabilityRefund)
		equal(t, "names the provider", strings.Contains(err.Error(), "custom-provider"), true)
		equal(t, "names the capability", strings.Contains(err.Error(), "REFUND"), true)
	})
}

func TestBuilder(t *testing.T) {
	t.Run("NewRecording declares every capability under the default id", func(t *testing.T) {
		provider := paymentstest.NewRecording()

		equal(t, "ID", provider.ID(), paymentstest.DefaultID)
		equal(t, "DefaultID", paymentstest.DefaultID, "recording")
		if got, want := provider.Capabilities(), payments.AllCapabilities(); !slices.Equal(got, want) {
			t.Errorf("Capabilities() = %v, want %v", got, want)
		}
	})
	t.Run("Capabilities with no arguments declares none", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Capabilities().Build()
		equal(t, "capability count", len(provider.Capabilities()), 0)
	})
	t.Run("Capabilities with arguments declares exactly those", func(t *testing.T) {
		provider := paymentstest.NewBuilder().
			Capabilities(payments.CapabilityRefund, payments.CapabilityHostedCheckout).
			Build()

		want := []payments.Capability{payments.CapabilityHostedCheckout, payments.CapabilityRefund}
		if got := provider.Capabilities(); !slices.Equal(got, want) {
			t.Errorf("Capabilities() = %v, want %v (declaration order, whatever order they were named in)", got, want)
		}
	})
	t.Run("Without removes only the named capabilities", func(t *testing.T) {
		provider := paymentstest.NewBuilder().
			Without(payments.CapabilityRefund, payments.CapabilityReconcile).
			Build()

		equal(t, "capability count", len(provider.Capabilities()), 8)
		equal(t, "Refund", payments.Supports(provider, payments.CapabilityRefund), false)
		equal(t, "Reconcile", payments.Supports(provider, payments.CapabilityReconcile), false)
		equal(t, "HostedCheckout", payments.Supports(provider, payments.CapabilityHostedCheckout), true)
	})
	t.Run("the last of Capabilities and Without wins", func(t *testing.T) {
		provider := paymentstest.NewBuilder().
			Capabilities(payments.CapabilityRefund).
			Without(payments.CapabilityRefund).
			Build()
		equal(t, "capability count", len(provider.Capabilities()), 9)
	})
	t.Run("the id is reflected in ID and in the unscripted-call message", func(t *testing.T) {
		provider := paymentstest.NewBuilder().ID("custom-provider").Build()

		equal(t, "ID", provider.ID(), "custom-provider")
		_, err := provider.StartCheckout(oneOffIntent(t, "order-1"))
		nothingScripted(t, err, "custom-provider", "StartCheckout")
	})
	t.Run("an empty id panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("ID(\"\") did not panic")
			}
		}()
		paymentstest.NewBuilder().ID("")
	})
	t.Run("an unknown capability panics", func(t *testing.T) {
		for name, build := range map[string]func(){
			"Capabilities": func() { paymentstest.NewBuilder().Capabilities("TELEPORTATION") },
			"Without":      func() { paymentstest.NewBuilder().Without("TELEPORTATION") },
		} {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("%s(unknown) did not panic", name)
					}
				}()
				build()
			}()
		}
	})
	t.Run("a built provider is not changed by the builder afterwards", func(t *testing.T) {
		builder := paymentstest.NewBuilder().ID("first")
		provider := builder.Build()
		builder.ID("second").Capabilities()

		equal(t, "ID", provider.ID(), "first")
		equal(t, "capability count", len(provider.Capabilities()), 10)
	})
	t.Run("Capabilities returns a copy", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		got := provider.Capabilities()
		got[0] = payments.CapabilityTokenization
		equal(t, "first capability", provider.Capabilities()[0], payments.CapabilityHostedCheckout)
	})
}

func TestSupports(t *testing.T) {
	t.Run("is true for a declared capability", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Without(payments.CapabilityRefund).Build()
		equal(t, "HostedCheckout", payments.Supports(provider, payments.CapabilityHostedCheckout), true)
	})
	t.Run("is false for an undeclared capability", func(t *testing.T) {
		provider := paymentstest.NewBuilder().Without(payments.CapabilityRefund).Build()
		equal(t, "Refund", payments.Supports(provider, payments.CapabilityRefund), false)
	})
}

func TestConcurrentUse(t *testing.T) {
	const workers = 64

	t.Run("parallel callers each get one distinct scripted answer and every call is logged", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		for i := 0; i < workers; i++ {
			provider.WillReturnCheckout(redirectTarget(t, fmt.Sprintf("checkout-%d", i)))
		}

		refs := make(chan string, workers)
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				target, err := provider.StartCheckout(oneOffIntent(t, fmt.Sprintf("order-%d", i)))
				if err != nil {
					t.Errorf("StartCheckout: %v", err)
					return
				}
				refs <- target.CheckoutRef
				_ = provider.Checkouts()
				_ = provider.ScriptExhausted()
			}()
		}
		wg.Wait()
		close(refs)

		seen := map[string]bool{}
		for ref := range refs {
			if seen[ref] {
				t.Errorf("answer %q was handed out twice", ref)
			}
			seen[ref] = true
		}
		equal(t, "distinct answers", len(seen), workers)
		equal(t, "calls logged", len(provider.Checkouts()), workers)
		equal(t, "ScriptExhausted", provider.ScriptExhausted(), true)
	})

	t.Run("scripting, calling, reading and resetting at once is safe", func(t *testing.T) {
		provider := paymentstest.NewRecording()
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(4)
			go func() {
				defer wg.Done()
				provider.WillReturnRefund(refundReceipt(t, "refund-1"))
			}()
			go func() {
				defer wg.Done()
				_, _ = provider.Refund(fullRefund(t, "payment-1"))
			}()
			go func() {
				defer wg.Done()
				_ = provider.Refunds()
				_, _ = provider.LastRefund()
				_ = provider.ScriptExhausted()
			}()
			go func() {
				defer wg.Done()
				provider.ResetCalls()
			}()
		}
		wg.Wait()
	})
}
