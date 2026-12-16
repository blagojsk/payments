// Package jsonx is the JSON reader and writer every Bankart request body, response and callback goes through.
// It is the Go counterpart of the Java library's internal Json class.
//
// It is hand-written, on the standard library alone, because encoding/json offers none of what this adapter
// needs together: object keys in document order, numbers as exact decimals at the scale they arrived with, a
// nesting-depth cap, and error messages that name the byte offset. Bankart's documents are large and
// polymorphic, but every shape this library reads or writes is fixed by its own model types, so a general JSON
// library's reach is not needed.
//
// The PARSER ([Parse], [ParseObject]) is strict on purpose. A callback endpoint is public and unauthenticated
// until the signature is checked, so this refuses malformed input rather than repairing it, caps nesting depth
// at [MaxDepth] so a hostile body cannot exhaust the stack through the recursive descent, and names the offset
// in every message. Offsets count bytes from zero (the Java side counts UTF-16 units; for ASCII they agree).
//
// The ACCESSORS on [Reader] keep the leniency the gateway's own documents need, and no more. An absent key or a
// JSON null is the normal case and answers the zero value. A scalar of the wrong JSON type is coerced, because
// the docs' examples disagree with their own field tables: an amount sent as a string in one example and a
// number in another, a code typed as a number and sent as "2016", a boolean sent as "false". A value of the
// wrong SHAPE (an object where text belongs, a string where a list belongs) is a [ShapeError], because a
// response that cannot be read must surface as an error rather than as a silent zero value. Go has no cheap
// exceptions, so a Reader records the FIRST shape error and keeps answering zero values; the caller reads
// [Reader.Err] once, after reading a whole document.
//
// Parsed values are: nil (JSON null), string, bool, [payments.Decimal], *[Object] and []any.
package jsonx

import (
	"github.com/blagojsk/payments/golang/payments"
)

// MaxDepth is how deep a document may nest before it is refused.
//
// Sixty-four is far beyond anything this gateway sends (a status response nests four or five) and far below
// what recursive descent needs to exhaust a stack.
const MaxDepth = 64

// Object is a parsed JSON object that remembers the order its keys appeared in. The zero value is an empty
// object ready for use. A nil *Object behaves as an empty, read-only object.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject returns an empty Object.
func NewObject() *Object {
	return &Object{values: map[string]any{}}
}

// Keys returns the keys in document order. The slice is a copy.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return append([]string(nil), o.keys...)
}

// Get returns the value for key (nil for a JSON null) and whether the key exists.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.values[key]
	return v, ok
}

// Has reports whether key exists, even when its value is a JSON null.
func (o *Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Len is the number of distinct keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Set stores v under key. The last write wins, and a key that already exists keeps its first position.
func (o *Object) Set(key string, v any) {
	if o.values == nil {
		o.values = map[string]any{}
	}
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = v
}

// SyntaxError is malformed JSON, with the byte offset it went wrong at.
//
// The offset is the whole point. A gateway that changes a field's shape and an attacker probing a webhook
// endpoint both arrive as "could not parse", and only the position tells an operator which of the two they
// are looking at.
type SyntaxError struct {
	// Message is the full text, ending in "at offset N".
	Message string
	// Offset is where in the document parsing stopped, counted in bytes from zero.
	Offset int
}

// Error returns Message.
func (e *SyntaxError) Error() string { return e.Message }

// ShapeError is a document that parsed but does not have the shape a model needs: an object where text
// belongs, a string where an array belongs. It exists so an unreadable response surfaces as an error rather
// than as a zero field a caller would act on.
type ShapeError struct {
	// Message names the key, the shape that was expected and the shape that was found.
	Message string
}

// Error returns Message.
func (e *ShapeError) Error() string { return e.Message }

// Amount is a request's amount: always a decimal string, never a JSON number, at the scale it was given. It
// answers nil for nil so the result can be passed straight to [Fields.Put], where a nil value is omitted.
func Amount(d *payments.Decimal) any {
	if d == nil {
		return nil
	}
	return d.String()
}
