package payments

import "time"

// Recurrence is a billing cadence: every PeriodLength units, optionally starting later than now and optionally
// after a trial.
//
// Which of Recurrence and a plan reference an adapter requires is a property of the provider rather than of this
// value. An adapter that cannot express what it is handed refuses by name instead of selling a one-off charge.
type Recurrence struct {
	// PeriodLength is how many Units make one billing period; positive.
	PeriodLength int
	Unit         PeriodUnit
	// StartAt defers the first charge; zero means now.
	StartAt time.Time
	// TrialDays is a free trial before the first charge; nil means none. When set it must be positive.
	TrialDays *int
}

// NewRecurrence refuses a missing unit, a non-positive period and a non-positive trial.
func NewRecurrence(periodLength int, unit PeriodUnit, startAt time.Time, trialDays *int) (Recurrence, error) {
	r := Recurrence{PeriodLength: periodLength, Unit: unit, StartAt: startAt, TrialDays: trialDays}
	return r, r.Validate()
}

// Validate applies the same refusals as [NewRecurrence] to a Recurrence built as a literal.
func (r Recurrence) Validate() error {
	if r.Unit == "" {
		return invalid("unit", "unit must not be null")
	}
	if r.PeriodLength <= 0 {
		return invalid("periodLength", "periodLength must be positive, got %d", r.PeriodLength)
	}
	if r.TrialDays != nil && *r.TrialDays <= 0 {
		return invalid("trialDays", "trialDays must be positive when set, got %d", *r.TrialDays)
	}
	return nil
}

// Monthly is one charge per month with no trial or start.
func Monthly() Recurrence { return Recurrence{PeriodLength: 1, Unit: PeriodMonth} }

// Yearly is one charge per year with no trial or start.
func Yearly() Recurrence { return Recurrence{PeriodLength: 1, Unit: PeriodYear} }

// Every is an arbitrary cadence, validated.
func Every(periodLength int, unit PeriodUnit) (Recurrence, error) {
	return NewRecurrence(periodLength, unit, time.Time{}, nil)
}

// StartingAt replaces only the start date.
func (r Recurrence) StartingAt(startAt time.Time) Recurrence {
	r.StartAt = startAt
	return r
}

// WithTrialDays replaces only the trial length. A non-positive value is returned as is and refused by
// [Recurrence.Validate], the way the Java record refuses it on construction.
func (r Recurrence) WithTrialDays(days int) Recurrence {
	r.TrialDays = &days
	return r
}
