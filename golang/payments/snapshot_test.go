package payments_test

import (
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
)

func TestSubscriptionSnapshot(t *testing.T) {
	observedAt := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

	coreRun(t, "refuses an absent subscription ref", func(t *testing.T) {
		_, err := payments.NewSnapshotBuilder("", payments.StatusActive, observedAt).Build()
		coreRefuses(t, err, "subscriptionRef")
	})
	coreRun(t, "refuses a blank subscription ref", func(t *testing.T) {
		_, err := payments.NewSnapshotBuilder("   ", payments.StatusActive, observedAt).Build()
		coreRefuses(t, err, "subscriptionRef")
	})
	coreRun(t, "refuses an absent status", func(t *testing.T) {
		_, err := payments.NewSnapshotBuilder("sub-1", "", observedAt).Build()
		coreRefuses(t, err, "status")
	})
	coreRun(t, "refuses an absent observedAt", func(t *testing.T) {
		_, err := payments.NewSnapshotBuilder("sub-1", payments.StatusActive, time.Time{}).Build()
		coreRefuses(t, err, "observedAt")
	})
	coreRun(t, "Validate applies the same refusals to a literal", func(t *testing.T) {
		coreRefuses(t, payments.SubscriptionSnapshot{Status: payments.StatusActive, ObservedAt: observedAt}.Validate(), "subscriptionRef")
		coreRefuses(t, payments.SubscriptionSnapshot{SubscriptionRef: "sub-1", ObservedAt: observedAt}.Validate(), "status")
		coreRefuses(t, payments.SubscriptionSnapshot{SubscriptionRef: "sub-1", Status: payments.StatusActive}.Validate(), "observedAt")
	})

	coreRun(t, "ActiveUntil is absent when no current period end was reported", func(t *testing.T) {
		snapshot := coreMust(payments.NewSnapshotBuilder("sub-1", payments.StatusIncomplete, observedAt).Build())
		_, present := snapshot.ActiveUntil()
		coreEqual(t, "ActiveUntil present", present, false)
	})
	coreRun(t, "ActiveUntil carries the current period end when reported", func(t *testing.T) {
		periodEnd := time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC)
		snapshot := coreMust(payments.NewSnapshotBuilder("sub-1", payments.StatusActive, observedAt).
			CurrentPeriodEnd(periodEnd).
			Build())
		got, present := snapshot.ActiveUntil()
		coreEqual(t, "ActiveUntil present", present, true)
		coreSameTime(t, "ActiveUntil", got, periodEnd)
	})

	coreRun(t, "the builder sets every field", func(t *testing.T) {
		plan := coreMust(payments.NewPlan("plan-1", "Gold"))
		amount := coreTenEuro()
		currentPeriodEnd := time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC)
		effectiveCancelDate := time.Date(2026, time.February, 15, 0, 0, 0, 0, time.UTC)
		trialEndsAt := time.Date(2026, time.January, 15, 0, 0, 0, 0, time.UTC)

		snapshot := coreMust(payments.NewSnapshotBuilder("sub-1", payments.StatusActive, observedAt).
			Plan(plan).
			Amount(&amount).
			CurrentPeriodEnd(currentPeriodEnd).
			CancelAtPeriodEnd(true).
			EffectiveCancelDate(effectiveCancelDate).
			TrialEndsAt(trialEndsAt).
			CustomerRef("cust-1").
			Build())

		coreEqual(t, "SubscriptionRef", snapshot.SubscriptionRef, "sub-1")
		coreEqual(t, "Status", snapshot.Status, payments.StatusActive)
		coreSameTime(t, "ObservedAt", snapshot.ObservedAt, observedAt)
		coreEqual(t, "Plan", snapshot.Plan, plan)
		coreSameMoney(t, "Amount", snapshot.Amount, amount)
		coreSameTime(t, "CurrentPeriodEnd", snapshot.CurrentPeriodEnd, currentPeriodEnd)
		coreEqual(t, "CancelAtPeriodEnd", snapshot.CancelAtPeriodEnd, true)
		coreSameTime(t, "EffectiveCancelDate", snapshot.EffectiveCancelDate, effectiveCancelDate)
		coreSameTime(t, "TrialEndsAt", snapshot.TrialEndsAt, trialEndsAt)
		coreEqual(t, "CustomerRef", snapshot.CustomerRef, "cust-1")
	})

	coreRun(t, "optional fields are absent unless set", func(t *testing.T) {
		snapshot := coreMust(payments.NewSnapshotBuilder("sub-1", payments.StatusActive, observedAt).Build())
		coreEqual(t, "Plan is absent", snapshot.Plan.IsZero(), true)
		coreEqual(t, "Amount is nil", snapshot.Amount == nil, true)
		coreEqual(t, "CancelAtPeriodEnd", snapshot.CancelAtPeriodEnd, false)
		coreEqual(t, "EffectiveCancelDate is zero", snapshot.EffectiveCancelDate.IsZero(), true)
		coreEqual(t, "TrialEndsAt is zero", snapshot.TrialEndsAt.IsZero(), true)
		coreEqual(t, "CustomerRef", snapshot.CustomerRef, "")
	})
}
