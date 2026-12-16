package payments_test

import (
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
)

func TestRecurrence(t *testing.T) {
	trial := func(days int) *int { return &days }

	coreRun(t, "refuses an absent unit", func(t *testing.T) {
		_, err := payments.NewRecurrence(1, "", time.Time{}, nil)
		coreRefuses(t, err, "unit")
	})
	coreRun(t, "refuses a zero period length", func(t *testing.T) {
		_, err := payments.NewRecurrence(0, payments.PeriodMonth, time.Time{}, nil)
		coreRefuses(t, err, "periodLength")
	})
	coreRun(t, "refuses a negative period length", func(t *testing.T) {
		_, err := payments.NewRecurrence(-1, payments.PeriodMonth, time.Time{}, nil)
		coreRefuses(t, err, "periodLength")
	})
	coreRun(t, "refuses zero trial days", func(t *testing.T) {
		_, err := payments.NewRecurrence(1, payments.PeriodMonth, time.Time{}, trial(0))
		coreRefuses(t, err, "trialDays")
	})
	coreRun(t, "refuses negative trial days", func(t *testing.T) {
		_, err := payments.NewRecurrence(1, payments.PeriodMonth, time.Time{}, trial(-3))
		coreRefuses(t, err, "trialDays")
	})
	coreRun(t, "absent trial days are legal", func(t *testing.T) {
		recurrence := coreMust(payments.NewRecurrence(1, payments.PeriodMonth, time.Time{}, nil))
		coreEqual(t, "TrialDays", recurrence.TrialDays == nil, true)
	})
	coreRun(t, "positive trial days are kept", func(t *testing.T) {
		recurrence := coreMust(payments.NewRecurrence(1, payments.PeriodMonth, time.Time{}, trial(7)))
		coreEqual(t, "TrialDays", *recurrence.TrialDays, 7)
	})

	coreRun(t, "Monthly is one per month with no trial or start", func(t *testing.T) {
		recurrence := payments.Monthly()
		coreEqual(t, "PeriodLength", recurrence.PeriodLength, 1)
		coreEqual(t, "Unit", recurrence.Unit, payments.PeriodMonth)
		coreEqual(t, "StartAt is zero", recurrence.StartAt.IsZero(), true)
		coreEqual(t, "TrialDays is nil", recurrence.TrialDays == nil, true)
		coreEqual(t, "Validate", recurrence.Validate() == nil, true)
	})
	coreRun(t, "Yearly is one per year", func(t *testing.T) {
		recurrence := payments.Yearly()
		coreEqual(t, "PeriodLength", recurrence.PeriodLength, 1)
		coreEqual(t, "Unit", recurrence.Unit, payments.PeriodYear)
	})
	coreRun(t, "Every builds an arbitrary cadence", func(t *testing.T) {
		recurrence := coreMust(payments.Every(2, payments.PeriodWeek))
		coreEqual(t, "PeriodLength", recurrence.PeriodLength, 2)
		coreEqual(t, "Unit", recurrence.Unit, payments.PeriodWeek)
	})
	coreRun(t, "Every validates the cadence", func(t *testing.T) {
		_, err := payments.Every(0, payments.PeriodDay)
		coreRefuses(t, err, "periodLength")
	})

	coreRun(t, "StartingAt replaces only the start date", func(t *testing.T) {
		start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
		recurrence := payments.Monthly().WithTrialDays(7).StartingAt(start)
		coreSameTime(t, "StartAt", recurrence.StartAt, start)
		coreEqual(t, "TrialDays", *recurrence.TrialDays, 7)
		coreEqual(t, "PeriodLength", recurrence.PeriodLength, 1)
		coreEqual(t, "Unit", recurrence.Unit, payments.PeriodMonth)
	})
	coreRun(t, "WithTrialDays replaces only the trial length", func(t *testing.T) {
		recurrence := coreMust(payments.Every(3, payments.PeriodDay)).WithTrialDays(14)
		coreEqual(t, "TrialDays", *recurrence.TrialDays, 14)
		coreEqual(t, "PeriodLength", recurrence.PeriodLength, 3)
		coreEqual(t, "Unit", recurrence.Unit, payments.PeriodDay)
	})
	coreRun(t, "StartingAt and WithTrialDays leave the original untouched", func(t *testing.T) {
		original := payments.Monthly()
		_ = original.StartingAt(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC))
		_ = original.WithTrialDays(5)
		coreEqual(t, "StartAt is zero", original.StartAt.IsZero(), true)
		coreEqual(t, "TrialDays is nil", original.TrialDays == nil, true)
	})
	coreRun(t, "a non-positive trial set with WithTrialDays is refused by Validate", func(t *testing.T) {
		coreRefuses(t, payments.Monthly().WithTrialDays(0).Validate(), "trialDays")
		coreRefuses(t, payments.Monthly().WithTrialDays(-1).Validate(), "trialDays")
	})
}
