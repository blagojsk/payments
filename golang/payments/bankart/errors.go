package bankart

import (
	"errors"
	"strconv"
)

// ErrBankart is matched, with [errors.Is], by every error this package raises, the Go form of Java's
// BankartException base class. The subtypes carry the distinction a caller can act on: retry it
// ([*TransportError]), fix the call ([*APIError]), or tell the customer ([*TransactionFailedError]).
var ErrBankart = errors.New("bankart error")

// Error is a failure with a message and, optionally, a cause, for the cases that have no richer type, such as a
// response the library could not read.
type Error struct {
	Message string
	Cause   error
}

func (e *Error) Error() string { return e.Message }

// Unwrap returns the cause, or nil.
func (e *Error) Unwrap() error { return e.Cause }

// Is reports whether target is [ErrBankart].
func (e *Error) Is(target error) bool { return target == ErrBankart }

// APIError is a general gateway error: the request itself was refused rather than a payment declined, or, with
// OutcomeUnknown set, the answer said nothing about it.
//
// The documented shape is {"success": false, "errorMessage": ..., "errorCode": ...}, and covers authentication
// failures, a bad signature (1004), validation errors (1002) and rate limiting (1009). The docs are explicit that
// the message is free text that may change, so branch on ErrorCode and never on the message.
type APIError struct {
	Message string
	// ErrorCode is the gateway's consolidated error code, or 0 when the response carried none.
	ErrorCode int
	// HTTPStatus is the status the response arrived under. The general error body is identical across statuses, so
	// this is what tells rate limiting (429) from a rejected credential (401) when the code alone is not enough.
	HTTPStatus int
	RawBody    string
	// OutcomeUnknown is true for an answer under any status but a 4xx that states no verdict of the gateway's, and for
	// a duplicate transaction (3004) on a transaction or status call: the payment may have gone through. Look the
	// transaction up; never repeat the call blind.
	OutcomeUnknown bool
}

func (e *APIError) Error() string { return e.Message }

// Is reports whether target is [ErrBankart].
func (e *APIError) Is(target error) bool { return target == ErrBankart }

// SignatureError means an inbound notification did not authenticate: the signature failed to match, or its Date
// fell outside the accepted window.
//
// Treat it as hostile input, not as a transient fault. Nothing in the payload may be trusted, so the transaction
// must not be advanced on the strength of it.
type SignatureError struct{ Message string }

func (e *SignatureError) Error() string { return e.Message }

// Is reports whether target is [ErrBankart].
func (e *SignatureError) Is(target error) bool { return target == ErrBankart }

// NotificationError means a notification body could not be parsed into the documented payload.
type NotificationError struct {
	Message string
	Cause   error
}

func (e *NotificationError) Error() string { return e.Message }

// Unwrap returns the cause, or nil.
func (e *NotificationError) Unwrap() error { return e.Cause }

// Is reports whether target is [ErrBankart].
func (e *NotificationError) Is(target error) bool { return target == ErrBankart }

// TransportError means the request never produced a gateway verdict: connection failure, timeout, or
// cancellation.
//
// The transaction's outcome is genuinely unknown here, which is not the same as failed. The gateway may still have
// processed it, so the recovery is a status lookup by merchantTransactionId, not a blind retry of the payment.
type TransportError struct {
	Message string
	Cause   error
}

func (e *TransportError) Error() string { return e.Message }

// Unwrap returns the cause, or nil.
func (e *TransportError) Unwrap() error { return e.Cause }

// Is reports whether target is [ErrBankart].
func (e *TransportError) Is(target error) bool { return target == ErrBankart }

// TransactionFailedError means the gateway accepted the request and answered returnType = ERROR: a transaction
// that failed or was declined.
//
// It is distinct from [*APIError] because the caller's response differs: the request was well-formed and there is
// a transaction on the gateway with a UUID, which Response carries. Declines belong to the customer ("your card
// was declined"); API errors belong to the integrator.
type TransactionFailedError struct{ Response TransactionResponse }

// NewTransactionFailedError wraps a failed transaction.
func NewTransactionFailedError(response TransactionResponse) *TransactionFailedError {
	return &TransactionFailedError{Response: response}
}

func (e *TransactionFailedError) Error() string {
	if first, ok := e.FirstError(); ok {
		return "Transaction " + e.Response.UUID + " failed: " + strconv.Itoa(first.ErrorCode) + " " + first.ErrorMessage
	}
	return "Transaction " + e.Response.UUID + " failed without a reported error"
}

// Is reports whether target is [ErrBankart].
func (e *TransactionFailedError) Is(target error) bool { return target == ErrBankart }

// Errors lists the gateway's reported errors.
func (e *TransactionFailedError) Errors() []TransactionError { return e.Response.Errors }

// FirstError is the error to act on, and whether there was one. The docs return an array without promising an
// order or a single element, so the first is a convention of this library, not of the gateway.
func (e *TransactionFailedError) FirstError() (TransactionError, bool) {
	if len(e.Response.Errors) == 0 {
		return TransactionError{}, false
	}
	return e.Response.Errors[0], true
}

// UUID is the gateway's identifier for the failed transaction.
func (e *TransactionFailedError) UUID() string { return e.Response.UUID }
