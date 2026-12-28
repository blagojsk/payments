package payments

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidArgument is matched by every error a constructor or builder returns for input it refuses, the
// Go spelling of Java's IllegalArgumentException and NullPointerException on a record's compact constructor.
var ErrInvalidArgument = errors.New("invalid argument")

// ErrPayment is matched, with [errors.Is], by every error an adapter raises at the SPI boundary. A caller
// that wants one catch-all checks this and nothing provider-shaped has to escape.
var ErrPayment = errors.New("payment error")

// ErrNothingScripted is returned by the recording test double when an operation is called with no answer
// queued for it.
var ErrNothingScripted = errors.New("nothing scripted")

// InvalidArgumentError names the field a constructor refused and why.
type InvalidArgumentError struct {
	Field   string
	Message string
}

func (e *InvalidArgumentError) Error() string { return e.Message }

// Is reports whether target is [ErrInvalidArgument].
func (e *InvalidArgumentError) Is(target error) bool { return target == ErrInvalidArgument }

func invalid(field, format string, args ...any) error {
	return &InvalidArgumentError{Field: field, Message: fmt.Sprintf(format, args...)}
}

// requireText refuses a blank string, naming the field.
func requireText(value, field string) error {
	if strings.TrimSpace(value) == "" {
		return invalid(field, "%s must not be blank", field)
	}
	return nil
}

// Error is a payment failure that carries only a message and, optionally, the cause. It is the base of the
// family: every other type here matches [ErrPayment] the same way.
type Error struct {
	Message string
	Cause   error
}

func (e *Error) Error() string { return e.Message }

// Unwrap returns the cause, or nil.
func (e *Error) Unwrap() error { return e.Cause }

// Is reports whether target is [ErrPayment].
func (e *Error) Is(target error) bool { return target == ErrPayment }

// DeclinedError means the provider refused the payment itself: a declined card, as opposed to a request that
// was malformed. It belongs to the buyer ("your card was declined").
type DeclinedError struct {
	Message string
	// Provider is the id of the adapter that raised this.
	Provider string
	// DeclineCode is the provider's consolidated code, never the acquirer's. Empty when none was given.
	DeclineCode string
}

func (e *DeclinedError) Error() string { return e.Message }

// Is reports whether target is [ErrPayment].
func (e *DeclinedError) Is(target error) bool { return target == ErrPayment }

// ProviderError means the request was rejected or the call failed. Check OutcomeUnknown before retrying
// anything: when it is true the payment may already have gone through.
type ProviderError struct {
	Message  string
	Provider string
	// Code is the provider's code for the refusal; empty when it gave none.
	Code string
	// OutcomeUnknown is true when no verdict was received (connection failure, timeout, an answer that does not
	// settle the call) or the transaction exists already, which is not the same as failed. The recovery is a status
	// lookup, not a blind retry.
	OutcomeUnknown bool
	Cause          error
}

func (e *ProviderError) Error() string { return e.Message }

// Unwrap returns the cause, or nil.
func (e *ProviderError) Unwrap() error { return e.Cause }

// Is reports whether target is [ErrPayment].
func (e *ProviderError) Is(target error) bool { return target == ErrPayment }

// UnsupportedCapabilityError means an operation was called whose [Capability] the provider does not declare.
type UnsupportedCapabilityError struct {
	Provider   string
	Capability Capability
}

// NewUnsupportedCapabilityError names the provider and the capability in its message.
func NewUnsupportedCapabilityError(provider string, capability Capability) *UnsupportedCapabilityError {
	return &UnsupportedCapabilityError{Provider: provider, Capability: capability}
}

func (e *UnsupportedCapabilityError) Error() string {
	return "Provider \"" + e.Provider + "\" does not support " + e.Capability.String()
}

// Is reports whether target is [ErrPayment].
func (e *UnsupportedCapabilityError) Is(target error) bool { return target == ErrPayment }

// WebhookVerificationError means an inbound webhook did not authenticate. Nothing in its payload was read.
type WebhookVerificationError struct {
	Message  string
	Provider string
	// Reason names the component that failed, e.g. "signature-mismatch".
	Reason string
}

func (e *WebhookVerificationError) Error() string { return e.Message }

// Is reports whether target is [ErrPayment].
func (e *WebhookVerificationError) Is(target error) bool { return target == ErrPayment }

// InvalidArgument is the error a constructor returns for input it refuses: it matches [ErrInvalidArgument] and
// names field in its message. Adapters use it so their own constructors refuse in the same way as this package's.
func InvalidArgument(field, format string, args ...any) error {
	return invalid(field, format, args...)
}

// RequireText returns an [InvalidArgument] error for a blank value, naming field ("field must not be blank").
func RequireText(value, field string) error { return requireText(value, field) }
