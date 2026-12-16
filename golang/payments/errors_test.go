package payments_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func TestPaymentError(t *testing.T) {
	coreRun(t, "carries a message alone", func(t *testing.T) {
		err := &payments.Error{Message: "something went wrong"}
		coreEqual(t, "Error()", err.Error(), "something went wrong")
		coreEqual(t, "Unwrap() is nil", errors.Unwrap(err) == nil, true)
	})
	coreRun(t, "carries a message and a cause", func(t *testing.T) {
		cause := errors.New("network reset")
		err := &payments.Error{Message: "something went wrong", Cause: cause}
		coreEqual(t, "Error()", err.Error(), "something went wrong")
		coreEqual(t, "Unwrap() is the cause", errors.Unwrap(err) == cause, true)
		coreEqual(t, "errors.Is the cause", errors.Is(err, cause), true)
	})
}

func TestDeclinedError(t *testing.T) {
	coreRun(t, "carries the provider and the decline code", func(t *testing.T) {
		err := &payments.DeclinedError{Message: "card declined", Provider: "bankart", DeclineCode: "insufficient_funds"}
		coreEqual(t, "Error()", err.Error(), "card declined")
		coreEqual(t, "Provider", err.Provider, "bankart")
		coreEqual(t, "DeclineCode", err.DeclineCode, "insufficient_funds")
	})
}

func TestProviderError(t *testing.T) {
	coreRun(t, "leaves OutcomeUnknown false unless told otherwise", func(t *testing.T) {
		err := &payments.ProviderError{Message: "request rejected", Provider: "bankart", Code: "invalid_request"}
		coreEqual(t, "Error()", err.Error(), "request rejected")
		coreEqual(t, "Provider", err.Provider, "bankart")
		coreEqual(t, "Code", err.Code, "invalid_request")
		coreEqual(t, "OutcomeUnknown", err.OutcomeUnknown, false)
		coreEqual(t, "Unwrap() is nil", errors.Unwrap(err) == nil, true)
	})
	coreRun(t, "honours OutcomeUnknown and a cause", func(t *testing.T) {
		cause := errors.New("timeout")
		err := &payments.ProviderError{Message: "call timed out", Provider: "bankart", OutcomeUnknown: true, Cause: cause}
		coreEqual(t, "OutcomeUnknown", err.OutcomeUnknown, true)
		coreEqual(t, "Unwrap() is the cause", errors.Unwrap(err) == cause, true)
		coreEqual(t, "errors.Is the cause", errors.Is(err, cause), true)
		coreEqual(t, "Code", err.Code, "")
	})
}

func TestUnsupportedCapabilityError(t *testing.T) {
	coreRun(t, "names the provider and the capability in its message", func(t *testing.T) {
		err := payments.NewUnsupportedCapabilityError("bankart", payments.CapabilityRefund)
		coreContains(t, "Error()", err.Error(), "bankart", "REFUND")
		coreEqual(t, "Provider", err.Provider, "bankart")
		coreEqual(t, "Capability", err.Capability, payments.CapabilityRefund)
	})
	coreRun(t, "has the documented wording", func(t *testing.T) {
		err := payments.NewUnsupportedCapabilityError("bankart", payments.CapabilityPlanChange)
		coreEqual(t, "Error()", err.Error(), `Provider "bankart" does not support PLAN_CHANGE`)
	})
}

func TestWebhookVerificationError(t *testing.T) {
	coreRun(t, "carries the provider and the failed component", func(t *testing.T) {
		err := &payments.WebhookVerificationError{Message: "signature did not match", Provider: "bankart", Reason: "signature"}
		coreEqual(t, "Error()", err.Error(), "signature did not match")
		coreEqual(t, "Provider", err.Provider, "bankart")
		coreEqual(t, "Reason", err.Reason, "signature")
	})
}

func TestEveryPaymentErrorMatchesErrPayment(t *testing.T) {
	cause := errors.New("cause")
	cases := []struct {
		name string
		err  error
	}{
		{"Error", &payments.Error{Message: "m"}},
		{"Error with a cause", &payments.Error{Message: "m", Cause: cause}},
		{"DeclinedError", &payments.DeclinedError{Message: "m", Provider: "p"}},
		{"ProviderError", &payments.ProviderError{Message: "m", Provider: "p"}},
		{"ProviderError with a cause", &payments.ProviderError{Message: "m", Provider: "p", Cause: cause}},
		{"UnsupportedCapabilityError", payments.NewUnsupportedCapabilityError("p", payments.CapabilityRefund)},
		{"WebhookVerificationError", &payments.WebhookVerificationError{Message: "m", Provider: "p"}},
	}
	for _, c := range cases {
		coreRun(t, c.name+" matches ErrPayment", func(t *testing.T) {
			coreEqual(t, "errors.Is ErrPayment", errors.Is(c.err, payments.ErrPayment), true)
		})
		coreRun(t, c.name+" still matches ErrPayment when wrapped", func(t *testing.T) {
			wrapped := fmt.Errorf("while charging: %w", c.err)
			coreEqual(t, "errors.Is ErrPayment", errors.Is(wrapped, payments.ErrPayment), true)
		})
		coreRun(t, c.name+" matches no other sentinel", func(t *testing.T) {
			coreEqual(t, "errors.Is ErrInvalidArgument", errors.Is(c.err, payments.ErrInvalidArgument), false)
			coreEqual(t, "errors.Is ErrNothingScripted", errors.Is(c.err, payments.ErrNothingScripted), false)
		})
	}
}

func TestErrorsAsRecoversTheConcreteType(t *testing.T) {
	coreRun(t, "a wrapped DeclinedError is recovered with its decline code", func(t *testing.T) {
		var err error = fmt.Errorf("checkout: %w", &payments.DeclinedError{Message: "no", Provider: "bankart", DeclineCode: "do_not_honor"})
		var declined *payments.DeclinedError
		coreEqual(t, "errors.As", errors.As(err, &declined), true)
		coreEqual(t, "DeclineCode", declined.DeclineCode, "do_not_honor")
	})
	coreRun(t, "a ProviderError is not a DeclinedError", func(t *testing.T) {
		var err error = &payments.ProviderError{Message: "m", Provider: "p"}
		var declined *payments.DeclinedError
		coreEqual(t, "errors.As", errors.As(err, &declined), false)
	})
	coreRun(t, "an UnsupportedCapabilityError is recovered with its capability", func(t *testing.T) {
		var err error = fmt.Errorf("refund: %w", payments.NewUnsupportedCapabilityError("p", payments.CapabilityReconcile))
		var unsupported *payments.UnsupportedCapabilityError
		coreEqual(t, "errors.As", errors.As(err, &unsupported), true)
		coreEqual(t, "Capability", unsupported.Capability, payments.CapabilityReconcile)
	})
}

func TestInvalidArgumentErrors(t *testing.T) {
	coreRun(t, "InvalidArgument matches ErrInvalidArgument and not ErrPayment", func(t *testing.T) {
		err := payments.InvalidArgument("widget", "widget %d is too big", 7)
		coreEqual(t, "errors.Is ErrInvalidArgument", errors.Is(err, payments.ErrInvalidArgument), true)
		coreEqual(t, "errors.Is ErrPayment", errors.Is(err, payments.ErrPayment), false)
		coreEqual(t, "Error()", err.Error(), "widget 7 is too big")
	})
	coreRun(t, "the field is recoverable with errors.As", func(t *testing.T) {
		var target *payments.InvalidArgumentError
		err := fmt.Errorf("outer: %w", payments.InvalidArgument("widget", "bad"))
		coreEqual(t, "errors.As", errors.As(err, &target), true)
		coreEqual(t, "Field", target.Field, "widget")
		coreEqual(t, "Message", target.Message, "bad")
	})
	coreRun(t, "RequireText accepts text", func(t *testing.T) {
		coreEqual(t, "RequireText", payments.RequireText("x", "field") == nil, true)
	})
	coreRun(t, "RequireText refuses an empty value, naming the field", func(t *testing.T) {
		err := payments.RequireText("", "field")
		coreRefuses(t, err, "field")
		coreEqual(t, "Error()", err.Error(), "field must not be blank")
	})
	coreRun(t, "RequireText refuses whitespace", func(t *testing.T) {
		coreRefuses(t, payments.RequireText(" \t\n", "field"), "field")
	})
}

func TestErrNothingScriptedIsItsOwnSentinel(t *testing.T) {
	coreRun(t, "matches nothing else", func(t *testing.T) {
		coreEqual(t, "ErrPayment", errors.Is(payments.ErrNothingScripted, payments.ErrPayment), false)
		coreEqual(t, "ErrInvalidArgument", errors.Is(payments.ErrNothingScripted, payments.ErrInvalidArgument), false)
		coreEqual(t, "itself, wrapped", errors.Is(fmt.Errorf("x: %w", payments.ErrNothingScripted), payments.ErrNothingScripted), true)
	})
}

func TestSupports(t *testing.T) {
	provider := coreStubProvider{capabilities: []payments.Capability{payments.CapabilityHostedCheckout, payments.CapabilityRecurringCheckout}}
	coreRun(t, "is true for a declared capability", func(t *testing.T) {
		coreEqual(t, "HostedCheckout", payments.Supports(provider, payments.CapabilityHostedCheckout), true)
		coreEqual(t, "RecurringCheckout", payments.Supports(provider, payments.CapabilityRecurringCheckout), true)
	})
	coreRun(t, "is false for an undeclared capability", func(t *testing.T) {
		coreEqual(t, "Refund", payments.Supports(provider, payments.CapabilityRefund), false)
	})
	coreRun(t, "is false for everything when none are declared", func(t *testing.T) {
		none := coreStubProvider{}
		for _, capability := range payments.AllCapabilities() {
			coreEqual(t, capability.String(), payments.Supports(none, capability), false)
		}
	})
}
