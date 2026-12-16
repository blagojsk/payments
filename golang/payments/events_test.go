package payments_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
)

// The Java file spells SubscriptionStatus.CANCELLED and EXPIRED through the enum. Their Go constants share a
// name with the SubscriptionCancelled and SubscriptionExpired events, so the tests name the wire values here once
// instead of depending on how that clash is resolved.
const (
	evCancelled = payments.StatusCancelled
	evExpired   = payments.StatusExpired
)

var evOccurredAt = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// evMustHeader is the header every test uses: evt-1 from bankart at evOccurredAt.
func evMustHeader(t *testing.T) payments.EventHeader {
	t.Helper()
	h, err := payments.NewHeaderBuilder("evt-1", "bankart", evOccurredAt).Build()
	if err != nil {
		t.Fatalf("building the header: %v", err)
	}
	return h
}

// evSetupFailure is what evMust panics with, so that evRun can tell a failed setup from a real panic.
type evSetupFailure struct{ err error }

// evMust returns v, or panics with an evSetupFailure when err is not nil. It takes the (value, error) pair
// straight from a constructor, which a helper that also took a *testing.T could not; evRun turns the panic into
// a failure of the subtest that hit it.
func evMust[T any](v T, err error) T {
	if err != nil {
		panic(evSetupFailure{err})
	}
	return v
}

// evRun is t.Run that reports an evMust failure as a failed subtest rather than a crashed test binary.
func evRun(t *testing.T, name string, body func(t *testing.T)) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				if f, ok := r.(evSetupFailure); ok {
					t.Fatalf("unexpected error: %v", f.err)
				}
				panic(r)
			}
		}()
		body(t)
	})
}

// evRefuses fails unless err matches ErrInvalidArgument and its message names field.
func evRefuses(t *testing.T, err error, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected a refusal naming %q, got none", field)
	}
	if !errors.Is(err, payments.ErrInvalidArgument) {
		t.Errorf("error %q does not match ErrInvalidArgument", err)
	}
	if !strings.Contains(err.Error(), field) {
		t.Errorf("error %q does not name %q", err, field)
	}
}

// evEqual fails unless got equals want.
func evEqual[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// evSameTime fails unless got is the same instant as want.
func evSameTime(t *testing.T, what string, got, want time.Time) {
	t.Helper()
	if !got.Equal(want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// evSameMoney fails unless got is present and equal to want.
func evSameMoney(t *testing.T, what string, got *payments.Money, want payments.Money) {
	t.Helper()
	if got == nil {
		t.Errorf("%s is nil, want %v", what, want)
		return
	}
	if !got.Equal(want) {
		t.Errorf("%s = %v, want %v", what, *got, want)
	}
}

// evTenEuro is Java's new Money(BigDecimal.TEN, "EUR").
func evTenEuro(t *testing.T) payments.Money {
	t.Helper()
	return evMust(payments.MoneyOf("10", "EUR"))
}

// evPlan is Plan.of(ref).
func evPlan(t *testing.T, ref string) payments.Plan {
	t.Helper()
	return evMust(payments.PlanOf(ref))
}

// evLabel switches over every event type. Deleting a case here makes the test below fail; adding a sixteenth
// event type without a case reaches the default, which labels it so the test names it.
func evLabel(e payments.Event) string {
	switch e.(type) {
	case payments.CheckoutCompleted:
		return "checkout-completed"
	case payments.PaymentSucceeded:
		return "payment-succeeded"
	case payments.PaymentFailed:
		return "payment-failed"
	case payments.SubscriptionCreated:
		return "subscription-created"
	case payments.SubscriptionRenewed:
		return "subscription-renewed"
	case payments.SubscriptionPlanChanged:
		return "subscription-plan-changed"
	case payments.SubscriptionCancelled:
		return "subscription-cancelled"
	case payments.SubscriptionExpired:
		return "subscription-expired"
	case payments.DunningExhausted:
		return "dunning-exhausted"
	case payments.TrialStarted:
		return "trial-started"
	case payments.TrialEnding:
		return "trial-ending"
	case payments.Refunded:
		return "refunded"
	case payments.ChargebackOpened:
		return "chargeback-opened"
	case payments.ChargebackReversed:
		return "chargeback-reversed"
	case payments.UnknownEvent:
		return "unknown-event"
	default:
		return "unlisted"
	}
}

func TestEventHeader(t *testing.T) {
	evRun(t, "refuses a null event id", func(t *testing.T) {
		_, err := payments.NewHeaderBuilder("", "bankart", evOccurredAt).Build()
		evRefuses(t, err, "eventId")
	})
	evRun(t, "refuses a blank event id", func(t *testing.T) {
		_, err := payments.NewHeaderBuilder("   ", "bankart", evOccurredAt).Build()
		evRefuses(t, err, "eventId")
	})
	evRun(t, "refuses a null provider", func(t *testing.T) {
		_, err := payments.NewHeaderBuilder("evt-1", "", evOccurredAt).Build()
		evRefuses(t, err, "provider")
	})
	evRun(t, "refuses a blank provider", func(t *testing.T) {
		_, err := payments.NewHeaderBuilder("evt-1", "   ", evOccurredAt).Build()
		evRefuses(t, err, "provider")
	})
	evRun(t, "refuses a null occurredAt", func(t *testing.T) {
		_, err := payments.NewHeaderBuilder("evt-1", "bankart", time.Time{}).Build()
		evRefuses(t, err, "occurredAt")
	})
	evRun(t, "acknowledgement defaults to the empty string when null", func(t *testing.T) {
		h := evMustHeader(t)
		evEqual(t, "acknowledgement", h.Acknowledgement, "")
	})
	evRun(t, "raw payload defaults to the empty string when null", func(t *testing.T) {
		h := evMustHeader(t)
		evEqual(t, "rawPayload", h.RawPayload, "")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		h := evMust(payments.NewHeaderBuilder("evt-1", "bankart", evOccurredAt).
			Acknowledgement("OK").
			RawPayload(`{"type":"payment.success"}`).
			Build())

		evEqual(t, "eventId", h.EventID, "evt-1")
		evEqual(t, "provider", h.Provider, "bankart")
		evSameTime(t, "occurredAt", h.OccurredAt, evOccurredAt)
		evEqual(t, "acknowledgement", h.Acknowledgement, "OK")
		evEqual(t, "rawPayload", h.RawPayload, `{"type":"payment.success"}`)
	})
}

func TestEventDefaultMethods(t *testing.T) {
	evRun(t, "event id delegates to the header", func(t *testing.T) {
		event := evMust(payments.NewCheckoutCompletedBuilder(evMustHeader(t), "checkout-1").Build())
		evEqual(t, "EventID", payments.EventID(event), evMustHeader(t).EventID)
	})
	evRun(t, "occurred at delegates to the header", func(t *testing.T) {
		event := evMust(payments.NewCheckoutCompletedBuilder(evMustHeader(t), "checkout-1").Build())
		evSameTime(t, "EventOccurredAt", payments.EventOccurredAt(event), evMustHeader(t).OccurredAt)
	})
	evRun(t, "acknowledgement delegates to the header", func(t *testing.T) {
		ackHeader := evMust(payments.NewHeaderBuilder("evt-1", "bankart", evOccurredAt).Acknowledgement("OK").Build())
		event := evMust(payments.NewCheckoutCompletedBuilder(ackHeader, "checkout-1").Build())
		evEqual(t, "Acknowledgement", payments.Acknowledgement(event), "OK")
	})
	evRun(t, "header of returns the header the event was built with", func(t *testing.T) {
		event := evMust(payments.NewCheckoutCompletedBuilder(evMustHeader(t), "checkout-1").Build())
		evEqual(t, "HeaderOf", payments.HeaderOf(event), evMustHeader(t))
	})
}

func TestEventExhaustiveSwitch(t *testing.T) {
	evRun(t, "a type switch labels every event type", func(t *testing.T) {
		h := evMustHeader(t)
		cases := []struct {
			event payments.Event
			want  string
		}{
			{evMust(payments.NewCheckoutCompletedBuilder(h, "checkout-1").Build()), "checkout-completed"},
			{evMust(payments.NewPaymentSucceededBuilder(h, "payment-1").Build()), "payment-succeeded"},
			{evMust(payments.NewPaymentFailedBuilder(h).Build()), "payment-failed"},
			{evMust(payments.NewSubscriptionCreatedBuilder(h, "sub-1", payments.StatusActive).Build()), "subscription-created"},
			{evMust(payments.NewSubscriptionRenewedBuilder(h, "sub-1", payments.StatusActive, evOccurredAt).Build()), "subscription-renewed"},
			{evMust(payments.NewSubscriptionPlanChangedBuilder(h, "sub-1", payments.StatusActive).
				From(evPlan(t, "old")).
				To(evPlan(t, "new")).
				Effective(payments.TimingImmediate, evOccurredAt).
				Build()), "subscription-plan-changed"},
			{evMust(payments.NewSubscriptionCancelledBuilder(h, "sub-1", evCancelled, payments.TimingImmediate, evOccurredAt).Build()), "subscription-cancelled"},
			{evMust(payments.NewSubscriptionExpiredBuilder(h, "sub-1", evOccurredAt).Build()), "subscription-expired"},
			{evMust(payments.NewDunningExhaustedBuilder(h, "sub-1", evExpired).Build()), "dunning-exhausted"},
			{evMust(payments.NewTrialStartedBuilder(h, "sub-1", evOccurredAt).Build()), "trial-started"},
			{evMust(payments.NewTrialEndingBuilder(h, "sub-1", evOccurredAt).Build()), "trial-ending"},
			{evMust(payments.NewRefundedBuilder(h, "refund-1").Build()), "refunded"},
			{evMust(payments.NewChargebackOpenedBuilder(h, "payment-1").Build()), "chargeback-opened"},
			{evMust(payments.NewChargebackReversedBuilder(h, "payment-1").Build()), "chargeback-reversed"},
			{evMust(payments.NewUnknownEvent(h, "invoice.paid")), "unknown-event"},
		}
		if len(cases) != 15 {
			t.Fatalf("the family has 15 events, the table lists %d", len(cases))
		}
		for _, c := range cases {
			evEqual(t, "label", evLabel(c.event), c.want)
		}
	})
}

func TestCheckoutCompleted(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewCheckoutCompletedBuilder(payments.EventHeader{}, "checkout-1").Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "metadata defaults to an empty map when null", func(t *testing.T) {
		event := evMust(payments.NewCheckoutCompletedBuilder(evMustHeader(t), "checkout-1").Build())
		if event.Metadata == nil || len(event.Metadata) != 0 {
			t.Errorf("Metadata = %#v, want a non-nil empty map", event.Metadata)
		}
	})
	evRun(t, "metadata is copied rather than aliased", func(t *testing.T) {
		source := map[string]string{"orderSource": "web"}
		event := evMust(payments.NewCheckoutCompletedBuilder(evMustHeader(t), "checkout-1").Metadata(source).Build())

		source["orderSource"] = "mobile"

		if len(event.Metadata) != 1 || event.Metadata["orderSource"] != "web" {
			t.Errorf("Metadata = %v, want only orderSource=web", event.Metadata)
		}
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		amount := evTenEuro(t)
		metadata := map[string]string{"orderSource": "web"}

		event := evMust(payments.NewCheckoutCompletedBuilder(evMustHeader(t), "checkout-1").
			MerchantReference("order-1").
			Amount(amount).
			PaymentRef("payment-1").
			Metadata(metadata).
			Build())

		evEqual(t, "Header", event.Header, evMustHeader(t))
		evEqual(t, "CheckoutRef", event.CheckoutRef, "checkout-1")
		evEqual(t, "MerchantReference", event.MerchantReference, "order-1")
		evSameMoney(t, "Amount", event.Amount, amount)
		evEqual(t, "PaymentRef", event.PaymentRef, "payment-1")
		if len(event.Metadata) != 1 || event.Metadata["orderSource"] != "web" {
			t.Errorf("Metadata = %v, want %v", event.Metadata, metadata)
		}
	})
}

func TestPaymentSucceeded(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewPaymentSucceededBuilder(payments.EventHeader{}, "payment-1").Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null payment ref", func(t *testing.T) {
		_, err := payments.NewPaymentSucceededBuilder(evMustHeader(t), "").Build()
		evRefuses(t, err, "paymentRef")
	})
	evRun(t, "refuses a blank payment ref", func(t *testing.T) {
		_, err := payments.NewPaymentSucceededBuilder(evMustHeader(t), "   ").Build()
		evRefuses(t, err, "paymentRef")
	})
	evRun(t, "subscription is empty for a one-off charge", func(t *testing.T) {
		event := evMust(payments.NewPaymentSucceededBuilder(evMustHeader(t), "payment-1").Build())
		if ref, ok := event.Subscription(); ok {
			t.Errorf("Subscription() = %q, true; want absent", ref)
		}
	})
	evRun(t, "subscription is present for a renewal cycle", func(t *testing.T) {
		event := evMust(payments.NewPaymentSucceededBuilder(evMustHeader(t), "payment-1").
			SubscriptionRef("sub-1").
			Build())
		ref, ok := event.Subscription()
		evEqual(t, "Subscription() present", ok, true)
		evEqual(t, "Subscription()", ref, "sub-1")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		amount := evTenEuro(t)
		event := evMust(payments.NewPaymentSucceededBuilder(evMustHeader(t), "payment-1").
			MerchantReference("order-1").
			Amount(amount).
			SubscriptionRef("sub-1").
			Build())

		evEqual(t, "PaymentRef", event.PaymentRef, "payment-1")
		evEqual(t, "MerchantReference", event.MerchantReference, "order-1")
		evSameMoney(t, "Amount", event.Amount, amount)
		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
	})
}

func TestPaymentFailed(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewPaymentFailedBuilder(payments.EventHeader{}).Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "subscription is empty for a one-off charge", func(t *testing.T) {
		event := evMust(payments.NewPaymentFailedBuilder(evMustHeader(t)).Build())
		if ref, ok := event.Subscription(); ok {
			t.Errorf("Subscription() = %q, true; want absent", ref)
		}
	})
	evRun(t, "subscription is present when this failure belongs to a cycle", func(t *testing.T) {
		event := evMust(payments.NewPaymentFailedBuilder(evMustHeader(t)).SubscriptionRef("sub-1").Build())
		ref, ok := event.Subscription()
		evEqual(t, "Subscription() present", ok, true)
		evEqual(t, "Subscription()", ref, "sub-1")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		amount := evTenEuro(t)
		event := evMust(payments.NewPaymentFailedBuilder(evMustHeader(t)).
			PaymentRef("payment-1").
			MerchantReference("order-1").
			Amount(amount).
			SubscriptionRef("sub-1").
			SubscriptionStatus(payments.StatusPastDue).
			DeclineCode("insufficient_funds").
			Reason("Card declined").
			Build())

		evEqual(t, "PaymentRef", event.PaymentRef, "payment-1")
		evEqual(t, "MerchantReference", event.MerchantReference, "order-1")
		evSameMoney(t, "Amount", event.Amount, amount)
		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evEqual(t, "SubscriptionStatus", event.SubscriptionStatus, payments.StatusPastDue)
		evEqual(t, "DeclineCode", event.DeclineCode, "insufficient_funds")
		evEqual(t, "Reason", event.Reason, "Card declined")
	})
}

func TestSubscriptionCreated(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewSubscriptionCreatedBuilder(payments.EventHeader{}, "sub-1", payments.StatusActive).Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null status", func(t *testing.T) {
		_, err := payments.NewSubscriptionCreatedBuilder(evMustHeader(t), "sub-1", "").Build()
		evRefuses(t, err, "status")
	})
	evRun(t, "refuses a null subscription ref", func(t *testing.T) {
		_, err := payments.NewSubscriptionCreatedBuilder(evMustHeader(t), "", payments.StatusActive).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := payments.NewSubscriptionCreatedBuilder(evMustHeader(t), "   ", payments.StatusActive).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		plan := evMust(payments.NewPlan("plan-1", "Gold"))
		amount := evTenEuro(t)
		currentPeriodEnd := time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC)
		trialEndsAt := time.Date(2026, time.January, 15, 0, 0, 0, 0, time.UTC)

		event := evMust(payments.NewSubscriptionCreatedBuilder(evMustHeader(t), "sub-1", payments.StatusTrialing).
			Plan(plan).
			Amount(amount).
			CurrentPeriodEnd(currentPeriodEnd).
			TrialEndsAt(trialEndsAt).
			CustomerRef("cust-1").
			MerchantReference("order-1").
			Build())

		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evEqual(t, "Status", event.Status, payments.StatusTrialing)
		evEqual(t, "Plan", event.Plan, plan)
		evSameMoney(t, "Amount", event.Amount, amount)
		evSameTime(t, "CurrentPeriodEnd", event.CurrentPeriodEnd, currentPeriodEnd)
		evSameTime(t, "TrialEndsAt", event.TrialEndsAt, trialEndsAt)
		evEqual(t, "CustomerRef", event.CustomerRef, "cust-1")
		evEqual(t, "MerchantReference", event.MerchantReference, "order-1")
	})
	evRun(t, "leaves the optional fields absent when none is set", func(t *testing.T) {
		event := evMust(payments.NewSubscriptionCreatedBuilder(evMustHeader(t), "sub-1", payments.StatusIncomplete).Build())

		evEqual(t, "Plan absent", event.Plan.IsZero(), true)
		evEqual(t, "Amount absent", event.Amount == nil, true)
		evEqual(t, "CurrentPeriodEnd absent", event.CurrentPeriodEnd.IsZero(), true)
		evEqual(t, "TrialEndsAt absent", event.TrialEndsAt.IsZero(), true)
	})
}

func TestSubscriptionRenewed(t *testing.T) {
	newBuilder := func(t *testing.T, ref string, status payments.SubscriptionStatus, end time.Time) *payments.SubscriptionRenewedBuilder {
		return payments.NewSubscriptionRenewedBuilder(evMustHeader(t), ref, status, end)
	}

	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewSubscriptionRenewedBuilder(payments.EventHeader{}, "sub-1", payments.StatusActive, evOccurredAt).Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null status", func(t *testing.T) {
		_, err := newBuilder(t, "sub-1", "", evOccurredAt).Build()
		evRefuses(t, err, "status")
	})
	evRun(t, "refuses a null current period end", func(t *testing.T) {
		_, err := newBuilder(t, "sub-1", payments.StatusActive, time.Time{}).Build()
		evRefuses(t, err, "currentPeriodEnd")
	})
	evRun(t, "refuses a null subscription ref", func(t *testing.T) {
		_, err := newBuilder(t, "", payments.StatusActive, evOccurredAt).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := newBuilder(t, "   ", payments.StatusActive, evOccurredAt).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		plan := evPlan(t, "plan-1")
		amount := evTenEuro(t)

		event := evMust(newBuilder(t, "sub-1", payments.StatusActive, evOccurredAt).
			Plan(plan).
			Amount(amount).
			PaymentRef("payment-1").
			Build())

		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evEqual(t, "Status", event.Status, payments.StatusActive)
		evSameTime(t, "CurrentPeriodEnd", event.CurrentPeriodEnd, evOccurredAt)
		evEqual(t, "Plan", event.Plan, plan)
		evSameMoney(t, "Amount", event.Amount, amount)
		evEqual(t, "PaymentRef", event.PaymentRef, "payment-1")
	})
}

func TestSubscriptionPlanChanged(t *testing.T) {
	// newBuilder is a fully valid change that each refusal then spoils in exactly one place.
	newBuilder := func(t *testing.T) *payments.SubscriptionPlanChangedBuilder {
		return payments.NewSubscriptionPlanChangedBuilder(evMustHeader(t), "sub-1", payments.StatusActive).
			From(evPlan(t, "basic")).
			To(evPlan(t, "gold")).
			Effective(payments.TimingImmediate, evOccurredAt)
	}

	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewSubscriptionPlanChangedBuilder(payments.EventHeader{}, "sub-1", payments.StatusActive).
			From(evPlan(t, "basic")).
			To(evPlan(t, "gold")).
			Effective(payments.TimingImmediate, evOccurredAt).
			Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null status", func(t *testing.T) {
		_, err := payments.NewSubscriptionPlanChangedBuilder(evMustHeader(t), "sub-1", "").
			From(evPlan(t, "basic")).
			To(evPlan(t, "gold")).
			Effective(payments.TimingImmediate, evOccurredAt).
			Build()
		evRefuses(t, err, "status")
	})
	evRun(t, "refuses a null previous plan", func(t *testing.T) {
		_, err := newBuilder(t).From(payments.Plan{}).Build()
		evRefuses(t, err, "previousPlan")
	})
	evRun(t, "refuses a null new plan", func(t *testing.T) {
		_, err := newBuilder(t).To(payments.Plan{}).Build()
		evRefuses(t, err, "newPlan")
	})
	evRun(t, "refuses a null timing", func(t *testing.T) {
		_, err := newBuilder(t).Effective("", evOccurredAt).Build()
		evRefuses(t, err, "timing")
	})
	evRun(t, "refuses a null effective at", func(t *testing.T) {
		_, err := newBuilder(t).Effective(payments.TimingImmediate, time.Time{}).Build()
		evRefuses(t, err, "effectiveAt")
	})
	evRun(t, "refuses a null subscription ref", func(t *testing.T) {
		_, err := payments.NewSubscriptionPlanChangedBuilder(evMustHeader(t), "", payments.StatusActive).
			From(evPlan(t, "basic")).
			To(evPlan(t, "gold")).
			Effective(payments.TimingImmediate, evOccurredAt).
			Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := payments.NewSubscriptionPlanChangedBuilder(evMustHeader(t), "   ", payments.StatusActive).
			From(evPlan(t, "basic")).
			To(evPlan(t, "gold")).
			Effective(payments.TimingImmediate, evOccurredAt).
			Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		previousPlan, newPlan := evPlan(t, "basic"), evPlan(t, "gold")

		event := evMust(payments.NewSubscriptionPlanChangedBuilder(evMustHeader(t), "sub-1", payments.StatusActive).
			From(previousPlan).
			To(newPlan).
			Effective(payments.TimingAtPeriodEnd, evOccurredAt).
			Build())

		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evEqual(t, "Status", event.Status, payments.StatusActive)
		evEqual(t, "PreviousPlan", event.PreviousPlan, previousPlan)
		evEqual(t, "NewPlan", event.NewPlan, newPlan)
		evEqual(t, "Timing", event.Timing, payments.TimingAtPeriodEnd)
		evSameTime(t, "EffectiveAt", event.EffectiveAt, evOccurredAt)
	})
}

func TestSubscriptionCancelled(t *testing.T) {
	newBuilder := func(t *testing.T, ref string, timing payments.EffectiveTiming) *payments.SubscriptionCancelledBuilder {
		return payments.NewSubscriptionCancelledBuilder(evMustHeader(t), ref, evCancelled, timing, evOccurredAt)
	}

	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewSubscriptionCancelledBuilder(payments.EventHeader{}, "sub-1", evCancelled, payments.TimingImmediate, evOccurredAt).Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null status", func(t *testing.T) {
		_, err := payments.NewSubscriptionCancelledBuilder(evMustHeader(t), "sub-1", "", payments.TimingImmediate, evOccurredAt).Build()
		evRefuses(t, err, "status")
	})
	evRun(t, "refuses a null timing", func(t *testing.T) {
		_, err := newBuilder(t, "sub-1", "").Build()
		evRefuses(t, err, "timing")
	})
	evRun(t, "refuses a null effective at", func(t *testing.T) {
		_, err := payments.NewSubscriptionCancelledBuilder(evMustHeader(t), "sub-1", evCancelled, payments.TimingImmediate, time.Time{}).Build()
		evRefuses(t, err, "effectiveAt")
	})
	evRun(t, "refuses a null subscription ref", func(t *testing.T) {
		_, err := newBuilder(t, "", payments.TimingImmediate).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := newBuilder(t, "   ", payments.TimingImmediate).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "ends at period end is true only when timing is at period end", func(t *testing.T) {
		event := evMust(newBuilder(t, "sub-1", payments.TimingAtPeriodEnd).Build())
		evEqual(t, "EndsAtPeriodEnd()", event.EndsAtPeriodEnd(), true)
	})
	evRun(t, "ends at period end is false when cancellation is immediate", func(t *testing.T) {
		event := evMust(newBuilder(t, "sub-1", payments.TimingImmediate).Build())
		evEqual(t, "EndsAtPeriodEnd()", event.EndsAtPeriodEnd(), false)
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		event := evMust(newBuilder(t, "sub-1", payments.TimingAtPeriodEnd).
			Reason("subscriber requested").
			Build())

		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evEqual(t, "Status", event.Status, evCancelled)
		evEqual(t, "Timing", event.Timing, payments.TimingAtPeriodEnd)
		evSameTime(t, "EffectiveAt", event.EffectiveAt, evOccurredAt)
		evEqual(t, "Reason", event.Reason, "subscriber requested")
	})
}

func TestSubscriptionExpired(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewSubscriptionExpiredBuilder(payments.EventHeader{}, "sub-1", evOccurredAt).Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null status", func(t *testing.T) {
		_, err := payments.NewSubscriptionExpiredBuilder(evMustHeader(t), "sub-1", evOccurredAt).Status("").Build()
		evRefuses(t, err, "status")
	})
	evRun(t, "refuses a null expired at", func(t *testing.T) {
		_, err := payments.NewSubscriptionExpiredBuilder(evMustHeader(t), "sub-1", time.Time{}).Build()
		evRefuses(t, err, "expiredAt")
	})
	evRun(t, "refuses a null subscription ref", func(t *testing.T) {
		_, err := payments.NewSubscriptionExpiredBuilder(evMustHeader(t), "", evOccurredAt).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := payments.NewSubscriptionExpiredBuilder(evMustHeader(t), "   ", evOccurredAt).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "builder defaults status to expired", func(t *testing.T) {
		event := evMust(payments.NewSubscriptionExpiredBuilder(evMustHeader(t), "sub-1", evOccurredAt).Build())
		evEqual(t, "Status", event.Status, evExpired)
	})
	evRun(t, "builder status overrides the default", func(t *testing.T) {
		event := evMust(payments.NewSubscriptionExpiredBuilder(evMustHeader(t), "sub-1", evOccurredAt).
			Status(evCancelled).
			Build())

		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evSameTime(t, "ExpiredAt", event.ExpiredAt, evOccurredAt)
		evEqual(t, "Status", event.Status, evCancelled)
	})
}

func TestDunningExhausted(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewDunningExhaustedBuilder(payments.EventHeader{}, "sub-1", evExpired).Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null status", func(t *testing.T) {
		_, err := payments.NewDunningExhaustedBuilder(evMustHeader(t), "sub-1", "").Build()
		evRefuses(t, err, "status")
	})
	evRun(t, "refuses a null subscription ref", func(t *testing.T) {
		_, err := payments.NewDunningExhaustedBuilder(evMustHeader(t), "", evExpired).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := payments.NewDunningExhaustedBuilder(evMustHeader(t), "   ", evExpired).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		amount := evTenEuro(t)
		event := evMust(payments.NewDunningExhaustedBuilder(evMustHeader(t), "sub-1", evExpired).
			Amount(amount).
			Attempts(4).
			LastPaymentRef("payment-4").
			Reason("retries exhausted").
			Build())

		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evEqual(t, "Status", event.Status, evExpired)
		evSameMoney(t, "Amount", event.Amount, amount)
		if event.Attempts == nil {
			t.Fatal("Attempts is nil, want 4")
		}
		evEqual(t, "Attempts", *event.Attempts, 4)
		evEqual(t, "LastPaymentRef", event.LastPaymentRef, "payment-4")
		evEqual(t, "Reason", event.Reason, "retries exhausted")
	})
	evRun(t, "attempts is absent when the provider did not say", func(t *testing.T) {
		event := evMust(payments.NewDunningExhaustedBuilder(evMustHeader(t), "sub-1", evExpired).Build())
		evEqual(t, "Attempts absent", event.Attempts == nil, true)
	})
}

func TestTrialStarted(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewTrialStartedBuilder(payments.EventHeader{}, "sub-1", evOccurredAt).Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null trial ends at", func(t *testing.T) {
		_, err := payments.NewTrialStartedBuilder(evMustHeader(t), "sub-1", time.Time{}).Build()
		evRefuses(t, err, "trialEndsAt")
	})
	evRun(t, "refuses a null subscription ref", func(t *testing.T) {
		_, err := payments.NewTrialStartedBuilder(evMustHeader(t), "", evOccurredAt).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := payments.NewTrialStartedBuilder(evMustHeader(t), "   ", evOccurredAt).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		plan := evPlan(t, "plan-1")
		event := evMust(payments.NewTrialStartedBuilder(evMustHeader(t), "sub-1", evOccurredAt).
			Plan(plan).
			Build())

		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evSameTime(t, "TrialEndsAt", event.TrialEndsAt, evOccurredAt)
		evEqual(t, "Plan", event.Plan, plan)
	})
}

func TestTrialEnding(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewTrialEndingBuilder(payments.EventHeader{}, "sub-1", evOccurredAt).Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null trial ends at", func(t *testing.T) {
		_, err := payments.NewTrialEndingBuilder(evMustHeader(t), "sub-1", time.Time{}).Build()
		evRefuses(t, err, "trialEndsAt")
	})
	evRun(t, "refuses a null subscription ref", func(t *testing.T) {
		_, err := payments.NewTrialEndingBuilder(evMustHeader(t), "", evOccurredAt).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := payments.NewTrialEndingBuilder(evMustHeader(t), "   ", evOccurredAt).Build()
		evRefuses(t, err, "subscriptionRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		amount := evTenEuro(t)
		event := evMust(payments.NewTrialEndingBuilder(evMustHeader(t), "sub-1", evOccurredAt).
			Amount(amount).
			Build())

		evEqual(t, "SubscriptionRef", event.SubscriptionRef, "sub-1")
		evSameTime(t, "TrialEndsAt", event.TrialEndsAt, evOccurredAt)
		evSameMoney(t, "Amount", event.Amount, amount)
	})
}

func TestRefunded(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewRefundedBuilder(payments.EventHeader{}, "refund-1").Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null refund ref", func(t *testing.T) {
		_, err := payments.NewRefundedBuilder(evMustHeader(t), "").Build()
		evRefuses(t, err, "refundRef")
	})
	evRun(t, "refuses a blank refund ref", func(t *testing.T) {
		_, err := payments.NewRefundedBuilder(evMustHeader(t), "   ").Build()
		evRefuses(t, err, "refundRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		amount := evTenEuro(t)
		event := evMust(payments.NewRefundedBuilder(evMustHeader(t), "refund-1").
			PaymentRef("payment-1").
			Amount(amount).
			MerchantReference("order-1").
			Reason("customer request").
			Build())

		evEqual(t, "RefundRef", event.RefundRef, "refund-1")
		evEqual(t, "PaymentRef", event.PaymentRef, "payment-1")
		evSameMoney(t, "Amount", event.Amount, amount)
		evEqual(t, "MerchantReference", event.MerchantReference, "order-1")
		evEqual(t, "Reason", event.Reason, "customer request")
	})
}

func TestChargebackOpened(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewChargebackOpenedBuilder(payments.EventHeader{}, "payment-1").Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null payment ref", func(t *testing.T) {
		_, err := payments.NewChargebackOpenedBuilder(evMustHeader(t), "").Build()
		evRefuses(t, err, "paymentRef")
	})
	evRun(t, "refuses a blank payment ref", func(t *testing.T) {
		_, err := payments.NewChargebackOpenedBuilder(evMustHeader(t), "   ").Build()
		evRefuses(t, err, "paymentRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		amount := evTenEuro(t)
		event := evMust(payments.NewChargebackOpenedBuilder(evMustHeader(t), "payment-1").
			ChargebackRef("chargeback-1").
			Amount(amount).
			ReasonCode("10.4").
			Reason("fraud").
			MerchantReference("order-1").
			Build())

		evEqual(t, "PaymentRef", event.PaymentRef, "payment-1")
		evEqual(t, "ChargebackRef", event.ChargebackRef, "chargeback-1")
		evSameMoney(t, "Amount", event.Amount, amount)
		evEqual(t, "ReasonCode", event.ReasonCode, "10.4")
		evEqual(t, "Reason", event.Reason, "fraud")
		evEqual(t, "MerchantReference", event.MerchantReference, "order-1")
	})
}

func TestChargebackReversed(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewChargebackReversedBuilder(payments.EventHeader{}, "payment-1").Build()
		evRefuses(t, err, "header")
	})
	evRun(t, "refuses a null payment ref", func(t *testing.T) {
		_, err := payments.NewChargebackReversedBuilder(evMustHeader(t), "").Build()
		evRefuses(t, err, "paymentRef")
	})
	evRun(t, "refuses a blank payment ref", func(t *testing.T) {
		_, err := payments.NewChargebackReversedBuilder(evMustHeader(t), "   ").Build()
		evRefuses(t, err, "paymentRef")
	})
	evRun(t, "builder sets every field", func(t *testing.T) {
		amount := evTenEuro(t)
		event := evMust(payments.NewChargebackReversedBuilder(evMustHeader(t), "payment-1").
			ChargebackRef("chargeback-1").
			Amount(amount).
			Reason("dispute won").
			MerchantReference("order-1").
			Build())

		evEqual(t, "PaymentRef", event.PaymentRef, "payment-1")
		evEqual(t, "ChargebackRef", event.ChargebackRef, "chargeback-1")
		evSameMoney(t, "Amount", event.Amount, amount)
		evEqual(t, "Reason", event.Reason, "dispute won")
		evEqual(t, "MerchantReference", event.MerchantReference, "order-1")
	})
}

func TestUnknownEvent(t *testing.T) {
	evRun(t, "refuses a null header", func(t *testing.T) {
		_, err := payments.NewUnknownEvent(payments.EventHeader{}, "invoice.paid")
		evRefuses(t, err, "header")
	})
	evRun(t, "of factory carries the provider event type", func(t *testing.T) {
		event := evMust(payments.NewUnknownEvent(evMustHeader(t), "invoice.paid"))
		evEqual(t, "Header", event.Header, evMustHeader(t))
		evEqual(t, "ProviderEventType", event.ProviderEventType, "invoice.paid")
	})
	evRun(t, "provider event type may be null", func(t *testing.T) {
		event := evMust(payments.NewUnknownEvent(evMustHeader(t), ""))
		evEqual(t, "ProviderEventType", event.ProviderEventType, "")
	})
}
