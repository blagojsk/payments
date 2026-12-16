package payments

// Plan identifies what a subscription is a subscription to.
type Plan struct {
	// Ref is the provider's plan, product or link identifier; never blank.
	Ref string
	// Name is a human-readable label, or empty.
	Name string
}

// NewPlan refuses a blank ref.
func NewPlan(ref, name string) (Plan, error) {
	if err := requireText(ref, "plan ref"); err != nil {
		return Plan{}, err
	}
	return Plan{Ref: ref, Name: name}, nil
}

// PlanOf is a plan known by its ref alone.
func PlanOf(ref string) (Plan, error) { return NewPlan(ref, "") }

// Validate applies the same refusal as [NewPlan] to a Plan built as a literal.
func (p Plan) Validate() error { return requireText(p.Ref, "plan ref") }

// IsZero reports whether the plan is absent.
func (p Plan) IsZero() bool { return p.Ref == "" && p.Name == "" }

// DisplayName is the name where there is one, and the ref otherwise.
func (p Plan) DisplayName() string {
	if p.Name != "" {
		return p.Name
	}
	return p.Ref
}
