package jsonx

import (
	"fmt"
	"maps"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/blagojsk/payments/golang/payments"
)

// Fields is an ordered list of name/value pairs for ONE JSON object, the Go counterpart of the
// LinkedHashMap the Java side passes to Json.write. Build it with [NewFields] and [Fields.Put].
type Fields struct {
	names  []string
	values []any
}

// NewFields returns an empty Fields.
func NewFields() *Fields { return &Fields{} }

// Put appends name with value and returns f so calls chain. A repeated name replaces the earlier value in
// place and keeps its first position.
func (f *Fields) Put(name string, value any) *Fields {
	if i := slices.Index(f.names, name); i >= 0 {
		f.values[i] = value
		return f
	}
	f.names = append(f.names, name)
	f.values = append(f.values, value)
	return f
}

// Write renders f as one compact JSON object, in the order the fields were put.
//
// A nil VALUE (or a typed nil pointer) is omitted rather than written as null: every request body is a sparse
// set of optional parameters, the gateway's schemas declare additionalProperties: false with no nullable
// fields, and this is what the library sent when Jackson wrote it with NON_NULL. The omission applies at
// every level of nesting. Use [WriteValue] to render a null as the literal.
//
// Write panics, as Java throws IllegalArgumentException, on a value of a type with no JSON rendering, which is
// a bug in the caller. [WriteChecked] is the same with an error instead.
func Write(f *Fields) string {
	out, err := WriteChecked(f)
	if err != nil {
		panic(err)
	}
	return out
}

// WriteChecked is [Write] answering an error instead of panicking for a type with no JSON rendering.
func WriteChecked(f *Fields) (string, error) {
	var out strings.Builder
	if err := appendFields(&out, f); err != nil {
		return "", err
	}
	return out.String(), nil
}

// WriteValue renders one JSON value: nil, string, bool, any integer type, [payments.Decimal] or
// *[payments.Decimal] (as plain number text, never scientific notation), *[big.Int], *[Fields], *[Object],
// map[string]any, map[string]string (keys sorted, since Go maps are unordered), []any, []string, []int,
// []*Fields, []*Object and []map[string]any. A named type whose underlying kind is a string, bool or integer
// is written as that kind.
//
// Unlike [Write] this renders a nil as the literal null: it is a value in its own right here rather than an
// omitted parameter. Floating point is refused (use a Decimal), as is any other type; the error says which.
func WriteValue(v any) (string, error) {
	var out strings.Builder
	if err := appendValue(&out, v); err != nil {
		return "", err
	}
	return out.String(), nil
}

// Quote returns the quoted, escaped JSON literal for s, with the quotes.
//
// Quote, backslash, backspace, form feed, newline, carriage return and tab take their short escapes; any other
// character below 0x20 becomes a lower-case \u00xx escape; everything else, non-ASCII included, and "/", "<",
// ">" and "&", is written as it is (nothing is HTML-escaped). Bytes that are not valid UTF-8 are written as
// U+FFFD so the output is always valid JSON.
func Quote(s string) string {
	var out strings.Builder
	appendString(&out, s)
	return out.String()
}

// nilish reports whether v is nil or a typed nil pointer of a type this package writes.
func nilish(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case *payments.Decimal:
		return x == nil
	case *Fields:
		return x == nil
	case *Object:
		return x == nil
	case *big.Int:
		return x == nil
	}
	return false
}

func appendFields(out *strings.Builder, f *Fields) error {
	out.WriteByte('{')
	first := true
	if f != nil {
		for i, name := range f.names {
			if nilish(f.values[i]) {
				continue
			}
			if !first {
				out.WriteByte(',')
			}
			first = false
			appendString(out, name)
			out.WriteByte(':')
			if err := appendValue(out, f.values[i]); err != nil {
				return err
			}
		}
	}
	out.WriteByte('}')
	return nil
}

func appendObject(out *strings.Builder, o *Object) error {
	out.WriteByte('{')
	first := true
	for _, key := range o.Keys() {
		value, _ := o.Get(key)
		if nilish(value) {
			continue
		}
		if !first {
			out.WriteByte(',')
		}
		first = false
		appendString(out, key)
		out.WriteByte(':')
		if err := appendValue(out, value); err != nil {
			return err
		}
	}
	out.WriteByte('}')
	return nil
}

// appendSorted writes a Go map as an object with its keys sorted, nil values omitted as in [Write].
func appendSorted[V any](out *strings.Builder, m map[string]V) error {
	out.WriteByte('{')
	first := true
	for _, key := range slices.Sorted(maps.Keys(m)) {
		value := any(m[key])
		if nilish(value) {
			continue
		}
		if !first {
			out.WriteByte(',')
		}
		first = false
		appendString(out, key)
		out.WriteByte(':')
		if err := appendValue(out, value); err != nil {
			return err
		}
	}
	out.WriteByte('}')
	return nil
}

func appendArray[V any](out *strings.Builder, items []V) error {
	out.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			out.WriteByte(',')
		}
		if err := appendValue(out, item); err != nil {
			return err
		}
	}
	out.WriteByte(']')
	return nil
}

func appendValue(out *strings.Builder, value any) error {
	if nilish(value) {
		out.WriteString("null")
		return nil
	}
	switch x := value.(type) {
	case string:
		appendString(out, x)
	case bool:
		out.WriteString(strconv.FormatBool(x))
	case int:
		out.WriteString(strconv.FormatInt(int64(x), 10))
	case int8:
		out.WriteString(strconv.FormatInt(int64(x), 10))
	case int16:
		out.WriteString(strconv.FormatInt(int64(x), 10))
	case int32:
		out.WriteString(strconv.FormatInt(int64(x), 10))
	case int64:
		out.WriteString(strconv.FormatInt(x, 10))
	case uint:
		out.WriteString(strconv.FormatUint(uint64(x), 10))
	case uint8:
		out.WriteString(strconv.FormatUint(uint64(x), 10))
	case uint16:
		out.WriteString(strconv.FormatUint(uint64(x), 10))
	case uint32:
		out.WriteString(strconv.FormatUint(uint64(x), 10))
	case uint64:
		out.WriteString(strconv.FormatUint(x, 10))
	case payments.Decimal:
		out.WriteString(x.String())
	case *payments.Decimal:
		out.WriteString(x.String())
	case *big.Int:
		out.WriteString(x.String())
	case *Fields:
		return appendFields(out, x)
	case *Object:
		return appendObject(out, x)
	case map[string]any:
		return appendSorted(out, x)
	case map[string]string:
		return appendSorted(out, x)
	case []any:
		return appendArray(out, x)
	case []string:
		return appendArray(out, x)
	case []int:
		return appendArray(out, x)
	case []*Fields:
		return appendArray(out, x)
	case []*Object:
		return appendArray(out, x)
	case []map[string]any:
		return appendArray(out, x)
	default:
		return appendNamedScalar(out, value)
	}
	return nil
}

// appendNamedScalar handles a named type such as `type Status string` by its underlying kind; anything else
// has no JSON rendering.
func appendNamedScalar(out *strings.Builder, value any) error {
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		appendString(out, rv.String())
	case reflect.Bool:
		out.WriteString(strconv.FormatBool(rv.Bool()))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		out.WriteString(strconv.FormatInt(rv.Int(), 10))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		out.WriteString(strconv.FormatUint(rv.Uint(), 10))
	default:
		return fmt.Errorf("no JSON rendering for %T", value)
	}
	return nil
}

func appendString(out *strings.Builder, s string) {
	s = strings.ToValidUTF8(s, "�")
	out.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(out, `\u%04x`, c)
			} else {
				out.WriteByte(c)
			}
		}
	}
	out.WriteByte('"')
}
