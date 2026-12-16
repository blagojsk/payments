package payments_test

import (
	"slices"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func TestAllCapabilities(t *testing.T) {
	coreRun(t, "lists ten capabilities in declaration order", func(t *testing.T) {
		want := []payments.Capability{
			payments.CapabilityHostedCheckout,
			payments.CapabilityRecurringCheckout,
			payments.CapabilityMachinePaymentURL,
			payments.CapabilityWebhookSignature,
			payments.CapabilityRefund,
			payments.CapabilitySubscriptions,
			payments.CapabilityCancelAtPeriodEnd,
			payments.CapabilityPlanChange,
			payments.CapabilityReconcile,
			payments.CapabilityTokenization,
		}
		got := payments.AllCapabilities()
		coreEqual(t, "length", len(got), 10)
		if !slices.Equal(got, want) {
			t.Errorf("AllCapabilities() = %v, want %v", got, want)
		}
	})
	coreRun(t, "names each capability as the Java enum does", func(t *testing.T) {
		want := []string{
			"HOSTED_CHECKOUT", "RECURRING_CHECKOUT", "MACHINE_PAYMENT_URL", "WEBHOOK_SIGNATURE", "REFUND",
			"SUBSCRIPTIONS", "CANCEL_AT_PERIOD_END", "PLAN_CHANGE", "RECONCILE", "TOKENIZATION",
		}
		for i, capability := range payments.AllCapabilities() {
			coreEqual(t, "String()", capability.String(), want[i])
		}
	})
	coreRun(t, "has no duplicates", func(t *testing.T) {
		seen := map[payments.Capability]bool{}
		for _, capability := range payments.AllCapabilities() {
			if seen[capability] {
				t.Errorf("%v listed twice", capability)
			}
			seen[capability] = true
		}
	})
	coreRun(t, "returns a fresh slice each call", func(t *testing.T) {
		first := payments.AllCapabilities()
		first[0] = payments.CapabilityTokenization
		coreEqual(t, "second call", payments.AllCapabilities()[0], payments.CapabilityHostedCheckout)
	})
}

func TestWireValues(t *testing.T) {
	coreRun(t, "period units", func(t *testing.T) {
		coreEqual(t, "day", string(payments.PeriodDay), "DAY")
		coreEqual(t, "week", string(payments.PeriodWeek), "WEEK")
		coreEqual(t, "month", string(payments.PeriodMonth), "MONTH")
		coreEqual(t, "year", string(payments.PeriodYear), "YEAR")
	})
	coreRun(t, "subscription statuses", func(t *testing.T) {
		coreEqual(t, "active", string(payments.StatusActive), "ACTIVE")
		coreEqual(t, "trialing", string(payments.StatusTrialing), "TRIALING")
		coreEqual(t, "past due", string(payments.StatusPastDue), "PAST_DUE")
		coreEqual(t, "cancelled", string(payments.StatusCancelled), "CANCELLED")
		coreEqual(t, "expired", string(payments.StatusExpired), "EXPIRED")
		coreEqual(t, "paused", string(payments.StatusPaused), "PAUSED")
		coreEqual(t, "incomplete", string(payments.StatusIncomplete), "INCOMPLETE")
		coreEqual(t, "unknown", string(payments.StatusUnknown), "UNKNOWN")
	})
	coreRun(t, "effective timings", func(t *testing.T) {
		coreEqual(t, "immediate", string(payments.TimingImmediate), "IMMEDIATE")
		coreEqual(t, "at period end", string(payments.TimingAtPeriodEnd), "AT_PERIOD_END")
	})
}
