package jsonx

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/blagojsk/payments/golang/payments"
)

// Reader reads typed fields out of a parsed [Object] with the leniency described in the package comment.
//
// It records the FIRST shape error and from then on keeps answering zero values, so a reader function can
// read a whole document straight through and check [Reader.Err] once at the end. A Reader created for a
// nested object passes its errors up to the Reader it came from.
type Reader struct {
	object *Object
	parent *Reader
	err    error
}

// NewReader wraps o. A nil o is allowed: every accessor then answers absent.
func NewReader(o *Object) *Reader { return &Reader{object: o} }

// Err is the first *[ShapeError] recorded, or nil if every field read so far had a readable shape.
func (r *Reader) Err() error { return r.err }

// Object is the object being read.
func (r *Reader) Object() *Object { return r.object }

// fail records err if it is the first, and reports it to the parent reader too.
func (r *Reader) fail(err *ShapeError) {
	if r.err == nil {
		r.err = err
	}
	if r.parent != nil {
		r.parent.fail(err)
	}
}

func (r *Reader) shape(key, expected string, value any) {
	r.fail(&ShapeError{Message: fmt.Sprintf(`"%s" must be %s, was %s`, key, expected, describe(value))})
}

// Value is the raw parsed value for key, or nil when absent or null; nothing is checked (Json.get).
func (r *Reader) Value(key string) any {
	v, _ := r.object.Get(key)
	return v
}

// Present reports whether key exists with a value other than JSON null.
func (r *Reader) Present(key string) bool { return r.Value(key) != nil }

// OptString is [Reader.String] that also says whether the field was present (neither absent nor null), for
// the callers that must tell an absent field from an empty one.
func (r *Reader) OptString(key string) (string, bool) {
	switch v := r.Value(key).(type) {
	case nil:
		return "", false
	case string:
		return v, true
	case payments.Decimal:
		return v.String(), true
	case bool:
		return fmt.Sprint(v), true
	default:
		r.shape(key, "text", v)
		return "", false
	}
}

// String is one text field, "" where absent or null. A number or boolean is rendered as text (a decimal in
// its plain form); an object or array is a shape error.
func (r *Reader) String(key string) string {
	s, _ := r.OptString(key)
	return s
}

// Decimal is one decimal field, from a JSON number or a numeric string, because the docs send amounts both
// ways. Nil where absent or null. A blank string, a string that is not a number and any other type are shape
// errors.
func (r *Reader) Decimal(key string) *payments.Decimal {
	switch v := r.Value(key).(type) {
	case nil:
		return nil
	case payments.Decimal:
		return &v
	case string:
		if isBlank(v) {
			r.shape(key, "a number", v)
			return nil
		}
		d, err := payments.ParseDecimal(strings.TrimFunc(v, func(c rune) bool { return c <= ' ' }))
		if err != nil {
			r.fail(&ShapeError{Message: fmt.Sprintf(`"%s" must be a number, was "%s"`, key, v)})
			return nil
		}
		return &d
	default:
		r.shape(key, "a number", v)
		return nil
	}
}

// Int is one integer field, from a JSON number or a numeric string: a callback's code is typed as a number
// and the docs' example sends "2016". A fractional or out-of-range value is a shape error rather than a
// truncation. Nil where absent or null.
func (r *Reader) Int(key string) *int {
	d := r.Decimal(key)
	if d == nil {
		return nil
	}
	n, ok := d.IntExact()
	if !ok {
		r.fail(&ShapeError{Message: fmt.Sprintf(`"%s" must be an integer, was %s`, key, d.String())})
		return nil
	}
	return &n
}

// IntOr is [Reader.Int] answering fallback where absent, for a primitive field such as errorCode.
func (r *Reader) IntOr(key string, fallback int) int {
	if n := r.Int(key); n != nil {
		return *n
	}
	return fallback
}

// Bool is one boolean field, from a JSON boolean or the strings "true" and "false" in any case. Nil where
// absent or null; anything else is a shape error.
func (r *Reader) Bool(key string) *bool {
	var out bool
	switch v := r.Value(key).(type) {
	case nil:
		return nil
	case bool:
		out = v
	case string:
		switch {
		case strings.EqualFold(v, "true"):
			out = true
		case strings.EqualFold(v, "false"):
			out = false
		default:
			r.shape(key, "a boolean", v)
			return nil
		}
	default:
		r.shape(key, "a boolean", v)
		return nil
	}
	return &out
}

// Flag is [Reader.Bool] answering false where absent, for a primitive field such as success.
func (r *Reader) Flag(key string) bool {
	b := r.Bool(key)
	return b != nil && *b
}

// Raw is one nested object, or nil where absent or null; any other type is a shape error. It is also what
// the Java side calls rawObject: an object passed through as parsed, for extraData, whose keys the gateway
// and its adapters define rather than this library.
func (r *Reader) Raw(key string) *Object {
	switch v := r.Value(key).(type) {
	case nil:
		return nil
	case *Object:
		return v
	default:
		r.shape(key, "an object", v)
		return nil
	}
}

// StringMap is an object of scalars, each rendered as text. Nil where absent. A JSON null value becomes "",
// since a Go string cannot be null; a nested object or array is a shape error naming that member. Go maps are
// unordered; use Raw(key).Keys() when document order matters.
func (r *Reader) StringMap(key string) map[string]string {
	nested := r.Raw(key)
	if nested == nil {
		return nil
	}
	out := make(map[string]string, nested.Len())
	child := &Reader{object: nested, parent: r}
	for _, name := range nested.Keys() {
		out[name] = child.String(name)
		if child.err != nil {
			return nil
		}
	}
	return out
}

// Nested is one nested object read through read, or nil where absent or null. A shape error recorded by the
// nested reader is recorded on r as well.
func Nested[T any](r *Reader, key string, read func(*Reader) T) *T {
	nested := r.Raw(key)
	if nested == nil {
		return nil
	}
	v := read(&Reader{object: nested, parent: r})
	return &v
}

// Items is an array of objects, each read through read. Nil where absent or null; a value that is not an
// array is a shape error on key, and an element that is not an object is a shape error on "key[]" (a null
// element included). An empty array answers an empty, non-nil slice.
func Items[T any](r *Reader, key string, read func(*Reader) T) []T {
	var items []any
	switch v := r.Value(key).(type) {
	case nil:
		return nil
	case []any:
		items = v
	default:
		r.shape(key, "an array", v)
		return nil
	}
	out := make([]T, 0, len(items))
	for _, item := range items {
		nested, ok := item.(*Object)
		if !ok {
			r.shape(key+"[]", "an object", item)
			return nil
		}
		out = append(out, read(&Reader{object: nested, parent: r}))
	}
	return out
}

// ObjectMap is an object of objects, each value read through read. Nil where absent or null; a member that is
// not an object is a shape error on "key.name" (a null member included). Go maps are unordered; use
// Raw(key).Keys() when document order matters.
func ObjectMap[T any](r *Reader, key string, read func(*Reader) T) map[string]T {
	nested := r.Raw(key)
	if nested == nil {
		return nil
	}
	out := make(map[string]T, nested.Len())
	for _, name := range nested.Keys() {
		value, _ := nested.Get(name)
		member, ok := value.(*Object)
		if !ok {
			r.shape(key+"."+name, "an object", value)
			return nil
		}
		out[name] = read(&Reader{object: member, parent: r})
	}
	return out
}

// Enum is one enum field, read from its text through fromWire. The bool says the field was present; fromWire
// is not consulted for an absent or null field, and the zero E is answered.
func Enum[E any](r *Reader, key string, fromWire func(string) E) (E, bool) {
	text, ok := r.OptString(key)
	if !ok {
		var zero E
		return zero, false
	}
	return fromWire(text), true
}

// describe names the shape of a parsed value for a ShapeError message.
func describe(value any) string {
	switch value.(type) {
	case nil:
		return "null"
	case *Object:
		return "an object"
	case []any:
		return "an array"
	case string:
		return "text"
	case payments.Decimal:
		return "a number"
	case bool:
		return "a boolean"
	default:
		return fmt.Sprintf("%T", value)
	}
}

// isBlank reports whether s is empty or only whitespace as Java's Character.isWhitespace sees it, which
// excludes the no-break spaces that unicode.IsSpace accepts.
func isBlank(s string) bool {
	for _, c := range s {
		if !isJavaWhitespace(c) {
			return false
		}
	}
	return true
}

func isJavaWhitespace(c rune) bool {
	switch {
	case c == 0xA0, c == 0x2007, c == 0x202F:
		return false
	case c >= 0x09 && c <= 0x0D, c >= 0x1C && c <= 0x1F:
		return true
	case c == 0x2028, c == 0x2029:
		return true
	}
	return unicode.Is(unicode.Zs, c)
}
