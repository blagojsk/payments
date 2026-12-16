package payments_test

import (
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func TestPlan(t *testing.T) {
	coreRun(t, "refuses an absent ref", func(t *testing.T) {
		_, err := payments.NewPlan("", "Name")
		coreRefuses(t, err, "ref")
	})
	coreRun(t, "refuses a blank ref", func(t *testing.T) {
		_, err := payments.NewPlan("   ", "Name")
		coreRefuses(t, err, "ref")
	})
	coreRun(t, "PlanOf refuses a blank ref", func(t *testing.T) {
		_, err := payments.PlanOf("  ")
		coreRefuses(t, err, "ref")
	})
	coreRun(t, "Validate applies the same refusal to a literal", func(t *testing.T) {
		coreRefuses(t, payments.Plan{Name: "Gold"}.Validate(), "ref")
		coreEqual(t, "valid literal", payments.Plan{Ref: "plan-1"}.Validate() == nil, true)
	})
	coreRun(t, "DisplayName falls back to the ref when no name was given", func(t *testing.T) {
		plan := coreMust(payments.PlanOf("plan-1"))
		coreEqual(t, "Name", plan.Name, "")
		coreEqual(t, "DisplayName", plan.DisplayName(), "plan-1")
	})
	coreRun(t, "DisplayName uses the name when given", func(t *testing.T) {
		plan := coreMust(payments.NewPlan("plan-1", "Gold Plan"))
		coreEqual(t, "DisplayName", plan.DisplayName(), "Gold Plan")
		coreEqual(t, "Ref", plan.Ref, "plan-1")
	})
	coreRun(t, "IsZero is true only for an absent plan", func(t *testing.T) {
		coreEqual(t, "zero value", payments.Plan{}.IsZero(), true)
		coreEqual(t, "built plan", coreMust(payments.PlanOf("plan-1")).IsZero(), false)
	})
}
