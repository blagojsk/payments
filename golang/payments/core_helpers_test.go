package payments_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
)

// coreSetupFailure is what coreMust panics with, so that coreRun can tell a failed fixture from a real panic.
type coreSetupFailure struct{ err error }

// coreMust returns v, or panics with a coreSetupFailure when err is not nil. It takes the (value, error) pair
// straight from a constructor, which a helper that also took a *testing.T could not; coreRun turns the panic
// into a failure of the subtest that hit it.
func coreMust[T any](v T, err error) T {
	if err != nil {
		panic(coreSetupFailure{err})
	}
	return v
}

// coreRun is t.Run that reports a coreMust failure as a failed subtest rather than a crashed test binary.
func coreRun(t *testing.T, name string, body func(t *testing.T)) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				if f, ok := r.(coreSetupFailure); ok {
					t.Fatalf("unexpected error: %v", f.err)
				}
				panic(r)
			}
		}()
		body(t)
	})
}

// coreRefuses fails unless err matches ErrInvalidArgument and its message names field.
func coreRefuses(t *testing.T, err error, field string) {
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

// coreEqual fails unless got equals want.
func coreEqual[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// coreSameTime fails unless got and want are the same instant.
func coreSameTime(t *testing.T, what string, got, want time.Time) {
	t.Helper()
	if !got.Equal(want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// coreSameMoney fails unless got is present and equal to want.
func coreSameMoney(t *testing.T, what string, got *payments.Money, want payments.Money) {
	t.Helper()
	if got == nil {
		t.Errorf("%s is nil, want %v", what, want)
		return
	}
	if !got.Equal(want) {
		t.Errorf("%s = %v, want %v", what, *got, want)
	}
}

// coreContains fails unless s contains every part.
func coreContains(t *testing.T, what, s string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(s, part) {
			t.Errorf("%s = %q, want it to contain %q", what, s, part)
		}
	}
}

// coreTenEuro is Java's new Money(BigDecimal.TEN, "EUR").
func coreTenEuro() payments.Money {
	return coreMust(payments.MoneyOf("10", "EUR"))
}

// coreStubProvider is a Provider that only knows its capabilities; every other method panics through the nil
// embedded interface, which is the point: the code under test must not call them.
type coreStubProvider struct {
	payments.Provider
	capabilities []payments.Capability
}

func (p coreStubProvider) Capabilities() []payments.Capability { return p.capabilities }

// coreRefusesField fails unless err matches ErrInvalidArgument and its Field is field. It is for refusals whose
// message does not itself contain the field name.
func coreRefusesField(t *testing.T, err error, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected a refusal of %q, got none", field)
	}
	if !errors.Is(err, payments.ErrInvalidArgument) {
		t.Errorf("error %q does not match ErrInvalidArgument", err)
	}
	var invalid *payments.InvalidArgumentError
	if !errors.As(err, &invalid) {
		t.Errorf("error %q is not an *InvalidArgumentError", err)
		return
	}
	if invalid.Field != field {
		t.Errorf("error %q has Field %q, want %q", err, invalid.Field, field)
	}
}
