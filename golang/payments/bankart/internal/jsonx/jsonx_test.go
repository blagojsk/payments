package jsonx_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
)

// The reader refuses what it cannot read, names where, and the writer's bytes are checked against
// encoding/json (test scope only) or an exact string written by hand, never against the reader it ships with.

// jxTree reads written JSON back through the standard library, the independent parser.
func jxTree(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("the writer produced something encoding/json cannot read: %s: %v", text, err)
	}
	return v
}

func jxObj(t *testing.T, text string) *jsonx.Object {
	t.Helper()
	o, err := jsonx.ParseObject(text)
	if err != nil {
		t.Fatalf("ParseObject(%q): %v", text, err)
	}
	return o
}

func jxReader(t *testing.T, text string) *jsonx.Reader {
	t.Helper()
	return jsonx.NewReader(jxObj(t, text))
}

func jxDec(text string) payments.Decimal { return payments.MustDecimal(text) }

func jxParse(t *testing.T, text string) any {
	t.Helper()
	v, err := jsonx.Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return v
}

// jxIsDecimal asserts v is a Decimal equal to want, scale included.
func jxIsDecimal(t *testing.T, v any, want string) {
	t.Helper()
	d, ok := v.(payments.Decimal)
	if !ok {
		t.Fatalf("got %#v (%T), want a Decimal %s", v, v, want)
	}
	if !d.Equal(jxDec(want)) {
		t.Fatalf("got %s (scale %d), want %s", d.String(), d.Scale(), want)
	}
}

func jxSyntax(t *testing.T, err error, offset int, reason string) {
	t.Helper()
	var se *jsonx.SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("got %v (%T), want a *SyntaxError", err, err)
	}
	if !strings.Contains(se.Message, reason) {
		t.Errorf("message %q does not contain %q", se.Message, reason)
	}
	if !strings.HasSuffix(se.Message, fmt.Sprintf("at offset %d", offset)) {
		t.Errorf("message %q does not end with offset %d", se.Message, offset)
	}
	if se.Offset != offset {
		t.Errorf("offset = %d, want %d", se.Offset, offset)
	}
	if se.Error() != se.Message {
		t.Errorf("Error() = %q, want the message", se.Error())
	}
}

func jxShape(t *testing.T, err error, message string) {
	t.Helper()
	var se *jsonx.ShapeError
	if !errors.As(err, &se) {
		t.Fatalf("got %v (%T), want a *ShapeError", err, err)
	}
	if message != "" && se.Message != message {
		t.Errorf("message = %q, want %q", se.Message, message)
	}
	if se.Error() != se.Message {
		t.Errorf("Error() = %q, want the message", se.Error())
	}
}

func jxNoErr(t *testing.T, r *jsonx.Reader) {
	t.Helper()
	if err := r.Err(); err != nil {
		t.Fatalf("unexpected shape error: %v", err)
	}
}

func jxKeys(t *testing.T, o *jsonx.Object, want ...string) {
	t.Helper()
	got := o.Keys()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("keys = %q, want %q", got, want)
	}
}

func jxWrite(t *testing.T, v any) string {
	t.Helper()
	s, err := jsonx.WriteValue(v)
	if err != nil {
		t.Fatalf("WriteValue(%#v): %v", v, err)
	}
	return s
}

func TestParsing(t *testing.T) {
	malformed := []struct {
		text   string
		offset int
		reason string
	}{
		{"", 0, "unexpected end of input"},
		{"   ", 3, "unexpected end of input"},
		{`{"a":1} x`, 8, "trailing content"},
		{"1 2", 2, "trailing content"},
		{"truex", 4, "trailing content"},
		{"{}{}", 2, "trailing content"},

		// numbers
		{"01", 1, "leading zero"},
		{"-01", 2, "leading zero"},
		{"00", 1, "leading zero"},
		{"-", 1, "expected a number"},
		{"-x", 1, "expected a number"},
		{"+1", 0, "expected a number"},
		{".5", 0, "expected a number"},
		{"1.", 2, "digit after the decimal point"},
		{"1.e5", 2, "digit after the decimal point"},
		{"1e", 2, "digit in the exponent"},
		{"1e+", 3, "digit in the exponent"},
		{"1E-", 3, "digit in the exponent"},
		{"NaN", 0, "expected a number"},

		// strings
		{`"abc`, 4, "unterminated string"},
		{`"`, 1, "unterminated string"},
		{`"a\`, 3, "unterminated escape"},
		{`"\x"`, 2, `invalid escape \x`},
		{`"\U0041"`, 2, `invalid escape \U`},
		{`"\u12"`, 3, `truncated \u escape`},
		{`"\u`, 3, `truncated \u escape`},
		{`"\u12G4"`, 5, "invalid hex digit"},
		{`"\uZZZZ"`, 3, "invalid hex digit"},
		{"\"a\nb\"", 2, "unescaped control character U+000A"},
		{"\"a\tb\"", 2, "unescaped control character U+0009"},
		{"\"\x00\"", 1, "unescaped control character U+0000"},
		{"\"\x1f\"", 1, "unescaped control character U+001F"},

		// objects
		{"{", 1, "expected a quoted object key"},
		{`{"a"`, 4, "expected ':'"},
		{`{"a" 1}`, 5, "expected ':'"},
		{`{"a":`, 5, "unexpected end of input"},
		{`{"a":1`, 6, "unterminated object"},
		{`{"a":1 "b":2}`, 7, "expected ',' or '}'"},
		{`{"a":1;}`, 6, "expected ',' or '}'"},
		{`{"a":1,}`, 7, "expected a quoted object key"},
		{`{1:2}`, 1, "expected a quoted object key"},
		{`{'a':1}`, 1, "expected a quoted object key"},
		{`{a:1}`, 1, "expected a quoted object key"},

		// arrays
		{"[", 1, "unexpected end of input"},
		{"[1", 2, "unterminated array"},
		{"[1 2]", 3, "expected ',' or ']'"},
		{"[1,]", 3, "expected a number"},
		{"[,1]", 1, "expected a number"},

		// literals
		{"tru", 0, "expected true"},
		{"True", 0, "expected a number"},
		{"fals", 0, "expected false"},
		{"falsy", 0, "expected false"},
		{"nul", 0, "expected null"},
		{"nil", 0, "expected null"},
		{"[tru]", 1, "expected true"},

		// whitespace is JSON's four characters and nothing else
		{"\f1", 0, "expected a number"},
		{"\u00a0{}", 0, "expected a number"},
	}
	t.Run("malformed input is refused, naming the offset and the reason", func(t *testing.T) {
		for _, tc := range malformed {
			t.Run(fmt.Sprintf("%q is refused at offset %d", tc.text, tc.offset), func(t *testing.T) {
				v, err := jsonx.Parse(tc.text)
				jxSyntax(t, err, tc.offset, tc.reason)
				if v != nil {
					t.Errorf("a refused document answered %#v", v)
				}
			})
		}
	})

	t.Run("a hostile exponent too large for a decimal is refused", func(t *testing.T) {
		_, err := jsonx.Parse("1e99999999999")
		jxSyntax(t, err, 0, "number out of range")
	})

	t.Run("a lone surrogate is replaced rather than refused", func(t *testing.T) {
		for _, text := range []string{`"\ud83d"`, `"\ude00"`, `"\ud83dx"`, `"\ud83d\ud83d"`, `"\ud83d\u0041"`, `"\ud83d\u00"`} {
			v, err := jsonx.Parse(text)
			if text == `"\ud83d\u00"` {
				// The second escape is what is wrong, and it is reported as such.
				jxSyntax(t, err, 9, "truncated")
				continue
			}
			if err != nil {
				t.Fatalf("Parse(%s): %v", text, err)
			}
			if s, _ := v.(string); !strings.Contains(s, "\uFFFD") {
				t.Errorf("Parse(%s) = %q, want a U+FFFD in it", text, s)
			}
		}
		if v := jxParse(t, `"\ud83d\u0041"`); v != "\uFFFDA" {
			t.Errorf("a high surrogate before an ordinary escape = %q", v)
		}
	})

	t.Run("reads every scalar type", func(t *testing.T) {
		if v := jxParse(t, "true"); v != true {
			t.Errorf("true = %#v", v)
		}
		if v := jxParse(t, "false"); v != false {
			t.Errorf("false = %#v", v)
		}
		if v := jxParse(t, "null"); v != nil {
			t.Errorf("null = %#v", v)
		}
		if v := jxParse(t, `"text"`); v != "text" {
			t.Errorf(`"text" = %#v`, v)
		}
		jxIsDecimal(t, jxParse(t, "0"), "0")
		jxIsDecimal(t, jxParse(t, "-0.5"), "-0.5")
		jxIsDecimal(t, jxParse(t, "12.50"), "12.50")
		jxIsDecimal(t, jxParse(t, "1E+3"), "1E+3")
		jxIsDecimal(t, jxParse(t, "2e-2"), "2e-2")
		jxIsDecimal(t, jxParse(t, "12345678901234567890.123456789"), "12345678901234567890.123456789")
	})

	t.Run("a number keeps the scale it arrived with", func(t *testing.T) {
		d := jxParse(t, "10.00").(payments.Decimal)
		if d.String() != "10.00" || d.Scale() != 2 {
			t.Errorf("10.00 came back as %s at scale %d", d.String(), d.Scale())
		}
	})

	t.Run("reads escapes", func(t *testing.T) {
		if v := jxParse(t, `"\" \\ \/ \b \f \n \r \t"`); v != "\" \\ / \b \f \n \r \t" {
			t.Errorf("short escapes = %q", v)
		}
		if v := jxParse(t, `"\u0041\u00e9\u00E9"`); v != "A\u00e9\u00e9" {
			t.Errorf("unicode escapes = %q", v)
		}
	})

	t.Run("a surrogate pair written as two \\u escapes reassembles into one code point", func(t *testing.T) {
		v := jxParse(t, `"\ud83d\ude00"`).(string)
		if v != "\U0001F600" {
			t.Errorf("pair = %q", v)
		}
		if r := []rune(v); len(r) != 1 || r[0] != 0x1F600 {
			t.Errorf("runes = %U", r)
		}
		if v := jxParse(t, `"\uD83D\uDE00!"`); v != "\U0001F600!" {
			t.Errorf("upper-case pair = %q", v)
		}
	})

	t.Run("keeps raw non-ASCII text", func(t *testing.T) {
		if v := jxParse(t, "\"\u00e9\U0001F600\""); v != "\u00e9\U0001F600" {
			t.Errorf("raw text = %q", v)
		}
	})

	t.Run("allows the four JSON whitespace characters everywhere", func(t *testing.T) {
		o := jxObj(t, " \t\r\n{ \"a\" \n:\t[ 1 ,\r2 ] ,\n\"b\" : { } } \n ")
		jxKeys(t, o, "a", "b")
		a, _ := o.Get("a")
		items := a.([]any)
		if len(items) != 2 {
			t.Fatalf("a = %#v", a)
		}
		jxIsDecimal(t, items[0], "1")
		jxIsDecimal(t, items[1], "2")
		b, _ := o.Get("b")
		if b.(*jsonx.Object).Len() != 0 {
			t.Errorf("b = %#v", b)
		}
	})

	t.Run("reads empty containers", func(t *testing.T) {
		if o := jxParse(t, "{}").(*jsonx.Object); o.Len() != 0 {
			t.Errorf("{} = %#v", o)
		}
		if l := jxParse(t, "[]").([]any); l == nil || len(l) != 0 {
			t.Errorf("[] = %#v", l)
		}
		nested := jxParse(t, "[[],{}]").([]any)
		if len(nested) != 2 || len(nested[0].([]any)) != 0 || nested[1].(*jsonx.Object).Len() != 0 {
			t.Errorf("[[],{}] = %#v", nested)
		}
	})

	t.Run("reads literals inside containers", func(t *testing.T) {
		got := jxParse(t, "[true,false,null]").([]any)
		if !reflect.DeepEqual(got, []any{true, false, nil}) {
			t.Errorf("literals = %#v", got)
		}
	})

	t.Run("keeps document order and lets the last duplicate win", func(t *testing.T) {
		o := jxObj(t, `{"z":1,"a":2,"z":3}`)
		jxKeys(t, o, "z", "a")
		z, _ := o.Get("z")
		jxIsDecimal(t, z, "3")
	})

	t.Run("a key may contain escapes and any character", func(t *testing.T) {
		o := jxObj(t, `{"3dsecure":1,"a\nb":2,"":3}`)
		jxKeys(t, o, "3dsecure", "a\nb", "")
	})

	t.Run("parseObject returns the object", func(t *testing.T) {
		o := jxObj(t, `{"a":"b"}`)
		v, ok := o.Get("a")
		if !ok || v != "b" || o.Len() != 1 {
			t.Errorf("got %#v, %v", v, ok)
		}
	})

	t.Run("parseObject refuses a top level that is not an object, at offset zero", func(t *testing.T) {
		for _, text := range []string{"[]", "[{}]", `"x"`, "1", "true", "null"} {
			t.Run(text, func(t *testing.T) {
				o, err := jsonx.ParseObject(text)
				jxSyntax(t, err, 0, "expected a JSON object")
				if o != nil {
					t.Errorf("answered %#v", o)
				}
			})
		}
	})

	t.Run("parseObject still reports malformed documents as such", func(t *testing.T) {
		_, err := jsonx.ParseObject(`{"a":`)
		jxSyntax(t, err, 5, "unexpected end of input")
	})
}

func TestDepth(t *testing.T) {
	arrays := func(depth int) string { return strings.Repeat("[", depth) + strings.Repeat("]", depth) }
	objects := func(depth int) string {
		return strings.Repeat(`{"a":`, depth) + "1" + strings.Repeat("}", depth)
	}

	t.Run("maxDepth is sixty-four", func(t *testing.T) {
		if jsonx.MaxDepth != 64 {
			t.Errorf("MaxDepth = %d", jsonx.MaxDepth)
		}
	})
	t.Run("exactly MaxDepth levels of arrays are accepted", func(t *testing.T) {
		if _, ok := jxParse(t, arrays(jsonx.MaxDepth)).([]any); !ok {
			t.Error("not a list")
		}
	})
	t.Run("exactly MaxDepth levels of objects are accepted", func(t *testing.T) {
		if !jxObj(t, objects(jsonx.MaxDepth)).Has("a") {
			t.Error("no key a")
		}
	})
	t.Run("one level past MaxDepth is refused at the bracket that exceeds it", func(t *testing.T) {
		_, err := jsonx.Parse(arrays(jsonx.MaxDepth + 1))
		jxSyntax(t, err, jsonx.MaxDepth, "nesting deeper than 64 levels")
	})
	t.Run("one level of objects past MaxDepth is refused", func(t *testing.T) {
		_, err := jsonx.ParseObject(objects(jsonx.MaxDepth + 1))
		jxSyntax(t, err, 5*jsonx.MaxDepth, "nesting deeper than 64 levels")
	})
	t.Run("a hostile depth fails cleanly instead of overflowing the stack", func(t *testing.T) {
		_, err := jsonx.Parse(strings.Repeat("[", 200_000))
		jxSyntax(t, err, jsonx.MaxDepth, "nesting deeper than 64 levels")
	})
	t.Run("depth is released when a container closes, so siblings do not accumulate", func(t *testing.T) {
		got := jxParse(t, "["+strings.Repeat("[],", 500)+"{}]").([]any)
		if len(got) != 501 {
			t.Errorf("len = %d", len(got))
		}
	})
	t.Run("depth is released after an empty container too", func(t *testing.T) {
		got := jxParse(t, "["+strings.Repeat("[[[[[[[[[[]]]]]]]]]],", 20)+"[]]").([]any)
		if len(got) != 21 {
			t.Errorf("len = %d", len(got))
		}
	})
}

func TestWriting(t *testing.T) {
	t.Run("write omits null values and keeps the order the fields were put", func(t *testing.T) {
		f := jsonx.NewFields().Put("b", "x").Put("skipped", nil).Put("a", 1).Put("alsoSkipped", nil).Put("c", true)
		if got := jsonx.Write(f); got != `{"b":"x","a":1,"c":true}` {
			t.Errorf("got %s", got)
		}
	})

	t.Run("a typed nil pointer is omitted like a nil", func(t *testing.T) {
		var d *payments.Decimal
		var o *jsonx.Object
		var n *jsonx.Fields
		var b *big.Int
		f := jsonx.NewFields().Put("d", d).Put("o", o).Put("n", n).Put("b", b).Put("k", 1)
		if got := jsonx.Write(f); got != `{"k":1}` {
			t.Errorf("got %s", got)
		}
		if got := jxWrite(t, []any{d, o, n, b}); got != `[null,null,null,null]` {
			t.Errorf("in a list: %s", got)
		}
	})

	t.Run("a repeated name replaces in place", func(t *testing.T) {
		f := jsonx.NewFields().Put("a", 1).Put("b", 2).Put("a", 3)
		if got := jsonx.Write(f); got != `{"a":3,"b":2}` {
			t.Errorf("got %s", got)
		}
	})

	t.Run("writes empty and all-null fields as empty objects", func(t *testing.T) {
		if got := jsonx.Write(jsonx.NewFields()); got != "{}" {
			t.Errorf("empty = %s", got)
		}
		if got := jsonx.Write(jsonx.NewFields().Put("a", nil)); got != "{}" {
			t.Errorf("all null = %s", got)
		}
		if got := jsonx.Write(nil); got != "{}" {
			t.Errorf("nil = %s", got)
		}
	})

	t.Run("writeValue renders a null as the literal null", func(t *testing.T) {
		if got := jxWrite(t, nil); got != "null" {
			t.Errorf("got %s", got)
		}
	})

	t.Run("writes every scalar", func(t *testing.T) {
		big, _ := new(big.Int).SetString("123456789012345678901234567890", 10)
		cases := []struct {
			in   any
			want string
		}{
			{"text", `"text"`},
			{true, "true"},
			{false, "false"},
			{7, "7"},
			{int8(-8), "-8"},
			{int16(-16), "-16"},
			{int32(-32), "-32"},
			{int64(-7), "-7"},
			{uint(1), "1"},
			{uint8(8), "8"},
			{uint16(16), "16"},
			{uint32(32), "32"},
			{uint64(1 << 63), "9223372036854775808"},
			{jxDec("1.5"), "1.5"},
			{big, "123456789012345678901234567890"},
		}
		for _, tc := range cases {
			if got := jxWrite(t, tc.in); got != tc.want {
				t.Errorf("%#v = %s, want %s", tc.in, got, tc.want)
			}
		}
	})

	t.Run("a named string, boolean or integer type is written as its kind", func(t *testing.T) {
		type status string
		type flag bool
		type code int
		type size uint
		if got := jxWrite(t, []any{status("ok"), flag(true), code(-3), size(4)}); got != `["ok",true,-3,4]` {
			t.Errorf("got %s", got)
		}
	})

	t.Run("a Decimal is written plain, never in scientific notation", func(t *testing.T) {
		cases := map[string]string{"1E+3": "1000", "9.99E+2": "999", "1E-9": "0.000000001", "-1.50": "-1.50", "0": "0"}
		for in, want := range cases {
			d := jxDec(in)
			if got := jxWrite(t, d); got != want {
				t.Errorf("%s = %s, want %s", in, got, want)
			}
			if got := jxWrite(t, &d); got != want {
				t.Errorf("&%s = %s, want %s", in, got, want)
			}
		}
	})

	t.Run("escapes quote, backslash and the named control characters", func(t *testing.T) {
		if got := jsonx.Quote("\"\\\b\f\n\r\t"); got != `"\"\\\b\f\n\r\t"` {
			t.Errorf("got %s", got)
		}
	})

	t.Run("escapes other control characters as lowercase unicode escapes", func(t *testing.T) {
		if got := jsonx.Quote("\u0000\u0001\u000b\u001f"); got != `"\u0000\u0001\u000b\u001f"` {
			t.Errorf("got %s", got)
		}
	})

	t.Run("characters from space up are written as they are", func(t *testing.T) {
		in := " /\u007f\u00e9\u20ac\U0001F600<>&\u2028"
		if got := jsonx.Quote(in); got != `"`+in+`"` {
			t.Errorf("got %s", got)
		}
		if got := jsonx.Quote(""); got != `""` {
			t.Errorf("empty = %s", got)
		}
	})

	t.Run("bytes that are not UTF-8 are written as U+FFFD so the output stays valid", func(t *testing.T) {
		if got := jsonx.Quote("a\xffb"); got != "\"a\uFFFDb\"" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("every escaped string reads back through encoding/json as the original", func(t *testing.T) {
		var every strings.Builder
		for c := rune(0); c < 0x80; c++ {
			every.WriteRune(c)
		}
		every.WriteString("\u00e9\u20ac\U0001F600\"\\")
		if got := jxTree(t, jsonx.Quote(every.String())); got != every.String() {
			t.Errorf("round trip lost something: %q", got)
		}
	})

	t.Run("escapes keys as well as values", func(t *testing.T) {
		f := jsonx.NewFields().Put("a\"b\n", "c\\d")
		if got := jsonx.Write(f); got != `{"a\"b\n":"c\\d"}` {
			t.Errorf("got %s", got)
		}
	})

	t.Run("writes nested objects and collections", func(t *testing.T) {
		inner := jsonx.NewFields().Put("k", "v").Put("dropped", nil)
		f := jsonx.NewFields().
			Put("list", []any{1, "two", nil, []any{true}, inner}).
			Put("map", inner).
			Put("empty", []any{}).
			Put("set", []string{"x", "y"})
		want := `{"list":[1,"two",null,[true],{"k":"v"}],"map":{"k":"v"},"empty":[],"set":["x","y"]}`
		got := jsonx.Write(f)
		if got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
		if !reflect.DeepEqual(jxTree(t, got), jxTree(t, want)) {
			t.Error("trees differ")
		}
	})

	t.Run("writes Go maps with sorted keys and without nulls", func(t *testing.T) {
		any1 := map[string]any{"b": 1, "a": "x", "gone": nil, "c": []string{"y"}}
		if got := jxWrite(t, any1); got != `{"a":"x","b":1,"c":["y"]}` {
			t.Errorf("map[string]any = %s", got)
		}
		str := map[string]string{"z": "1", "m": "2", "a": "3"}
		if got := jxWrite(t, str); got != `{"a":"3","m":"2","z":"1"}` {
			t.Errorf("map[string]string = %s", got)
		}
		if got := jxWrite(t, map[string]string{}); got != "{}" {
			t.Errorf("empty = %s", got)
		}
	})

	t.Run("writes the typed slices", func(t *testing.T) {
		a := jsonx.NewFields().Put("n", 1)
		b := jsonx.NewObject()
		b.Set("k", jxDec("2.50"))
		b.Set("nil", nil)
		cases := []struct {
			in   any
			want string
		}{
			{[]int{1, 2}, "[1,2]"},
			{[]string{}, "[]"},
			{[]*jsonx.Fields{a, nil, a}, `[{"n":1},null,{"n":1}]`},
			{[]*jsonx.Object{b}, `[{"k":2.50}]`},
			{[]map[string]any{{"x": true}}, `[{"x":true}]`},
		}
		for _, tc := range cases {
			if got := jxWrite(t, tc.in); got != tc.want {
				t.Errorf("%#v = %s, want %s", tc.in, got, tc.want)
			}
		}
	})

	t.Run("a parsed object is written back in document order, nulls omitted", func(t *testing.T) {
		o := jxObj(t, `{"z":1.50,"a":[1,null,{"q":null,"r":"s"}],"n":null,"t":true,"s":"x"}`)
		if got := jxWrite(t, o); got != `{"z":1.50,"a":[1,null,{"r":"s"}],"t":true,"s":"x"}` {
			t.Errorf("got %s", got)
		}
	})

	t.Run("a null inside a list is written as null, because position matters there", func(t *testing.T) {
		if got := jxWrite(t, []any{nil, "a", nil}); got != `[null,"a",null]` {
			t.Errorf("got %s", got)
		}
	})

	t.Run("a written document is valid JSON to an independent parser", func(t *testing.T) {
		f := jsonx.NewFields().
			Put("amount", jxDec("1E+3")).
			Put("text", "q\"u\\o\nte\u0001").
			Put("n", 12).
			Put("nested", map[string]any{"x": []any{1, 2}})
		tree := jxTree(t, jsonx.Write(f)).(map[string]any)
		if tree["amount"] != float64(1000) {
			t.Errorf("amount = %#v", tree["amount"])
		}
		if tree["text"] != "q\"u\\o\nte\u0001" {
			t.Errorf("text = %#v", tree["text"])
		}
		if tree["n"] != float64(12) {
			t.Errorf("n = %#v", tree["n"])
		}
		if x := tree["nested"].(map[string]any)["x"].([]any); len(x) != 2 {
			t.Errorf("x = %#v", x)
		}
	})

	t.Run("a document survives its own parser", func(t *testing.T) {
		text := `{"a":[1.50,"x\ny",true],"b":{"c":"d"}}`
		if got := jxWrite(t, jxObj(t, text)); got != text {
			t.Errorf("got %s", got)
		}
	})

	t.Run("refuses a type with no JSON rendering", func(t *testing.T) {
		cases := []struct {
			in   any
			want string
		}{
			{struct{}{}, "struct {}"},
			{1.5, "float64"},
			{float32(1.5), "float32"},
			{func() {}, "func()"},
			{make(chan int), "chan int"},
			{[]float64{1}, "[]float64"},
			{map[string]int{"a": 1}, "map[string]int"},
		}
		for _, tc := range cases {
			_, err := jsonx.WriteValue(tc.in)
			if err == nil || !strings.Contains(err.Error(), "no JSON rendering for "+tc.want) {
				t.Errorf("WriteValue(%T) error = %v", tc.in, err)
			}
		}
	})

	t.Run("refuses an unsupported type nested inside a document", func(t *testing.T) {
		deep := []any{map[string]any{"deep": struct{}{}}}
		f := jsonx.NewFields().Put("ok", 1).Put("bad", deep)

		if _, err := jsonx.WriteChecked(f); err == nil {
			t.Error("WriteChecked accepted it")
		}
		func() {
			defer func() {
				r := recover()
				err, ok := r.(error)
				if !ok || !strings.Contains(err.Error(), "no JSON rendering for struct {}") {
					t.Errorf("Write panicked with %v", r)
				}
			}()
			jsonx.Write(f)
		}()

		// The same through every container the writer descends into.
		nested := []any{
			jsonx.NewFields().Put("x", struct{}{}),
			func() *jsonx.Object { o := jsonx.NewObject(); o.Set("x", struct{}{}); return o }(),
			map[string]string(nil),
			[]any{struct{}{}},
			[]*jsonx.Fields{jsonx.NewFields().Put("x", struct{}{})},
			map[string]any{"x": struct{}{}},
		}
		for _, v := range nested {
			if _, err := jsonx.WriteValue(v); err == nil && fmt.Sprintf("%T", v) != "map[string]string" {
				t.Errorf("WriteValue(%T) accepted an unsupported member", v)
			}
		}
		if _, err := jsonx.WriteValue([]any{1, struct{}{}}); err == nil {
			t.Error("a list member was accepted")
		}
	})
}

func TestObject(t *testing.T) {
	t.Run("set keeps the first position and the last value", func(t *testing.T) {
		o := jsonx.NewObject()
		o.Set("b", 1)
		o.Set("a", 2)
		o.Set("b", 3)
		jxKeys(t, o, "b", "a")
		if v, ok := o.Get("b"); !ok || v != 3 {
			t.Errorf("b = %v, %v", v, ok)
		}
		if o.Len() != 2 {
			t.Errorf("Len = %d", o.Len())
		}
	})

	t.Run("get tells a null value from an absent key", func(t *testing.T) {
		o := jxObj(t, `{"nil":null}`)
		if v, ok := o.Get("nil"); v != nil || !ok {
			t.Errorf("nil = %v, %v", v, ok)
		}
		if v, ok := o.Get("absent"); v != nil || ok {
			t.Errorf("absent = %v, %v", v, ok)
		}
		if !o.Has("nil") || o.Has("absent") {
			t.Error("Has disagrees with Get")
		}
	})

	t.Run("Keys returns a copy", func(t *testing.T) {
		o := jxObj(t, `{"a":1}`)
		o.Keys()[0] = "changed"
		jxKeys(t, o, "a")
	})

	t.Run("a nil object is empty and read-only", func(t *testing.T) {
		var o *jsonx.Object
		if o.Len() != 0 || o.Has("k") || o.Keys() != nil {
			t.Error("a nil object is not empty")
		}
		if _, ok := o.Get("k"); ok {
			t.Error("a nil object has a key")
		}
	})

	t.Run("the zero value is ready for use", func(t *testing.T) {
		var o jsonx.Object
		o.Set("k", "v")
		if v, _ := o.Get("k"); v != "v" {
			t.Errorf("k = %v", v)
		}
	})
}

func TestAccessors(t *testing.T) {
	t.Run("string reads text and coerces scalars", func(t *testing.T) {
		r := jxReader(t, `{"s":"x","n":12.50,"e":1E+3,"t":true,"f":false,"nil":null}`)

		for key, want := range map[string]string{"s": "x", "n": "12.50", "e": "1000", "t": "true", "f": "false", "nil": "", "absent": ""} {
			if got := r.String(key); got != want {
				t.Errorf("String(%q) = %q, want %q", key, got, want)
			}
		}
		jxNoErr(t, r)
	})

	t.Run("a nil object answers absent everywhere", func(t *testing.T) {
		r := jsonx.NewReader(nil)
		if r.String("k") != "" || r.Decimal("k") != nil || r.Int("k") != nil || r.IntOr("k", 9) != 9 ||
			r.Bool("k") != nil || r.Flag("k") || r.Raw("k") != nil || r.Value("k") != nil || r.Present("k") ||
			r.StringMap("k") != nil || r.Object() != nil {
			t.Error("a nil object answered something")
		}
		if jsonx.Items(r, "k", func(*jsonx.Reader) int { return 1 }) != nil ||
			jsonx.ObjectMap(r, "k", func(*jsonx.Reader) int { return 1 }) != nil ||
			jsonx.Nested(r, "k", func(*jsonx.Reader) int { return 1 }) != nil {
			t.Error("a generic accessor answered something")
		}
		if _, ok := jsonx.Enum(r, "k", func(s string) string { return s }); ok {
			t.Error("Enum answered present")
		}
		jxNoErr(t, r)
	})

	t.Run("the reader exposes the object it reads", func(t *testing.T) {
		o := jxObj(t, `{"a":1}`)
		if jsonx.NewReader(o).Object() != o {
			t.Error("Object() is not the wrapped object")
		}
	})

	t.Run("value returns the raw parsed value without checking", func(t *testing.T) {
		r := jxReader(t, `{"o":{},"a":[],"n":null,"x":1}`)
		if _, ok := r.Value("o").(*jsonx.Object); !ok {
			t.Error("o is not an object")
		}
		if _, ok := r.Value("a").([]any); !ok {
			t.Error("a is not a list")
		}
		if r.Value("n") != nil || r.Value("absent") != nil {
			t.Error("null or absent is not nil")
		}
		if !r.Present("x") || r.Present("n") || r.Present("absent") {
			t.Error("Present disagrees")
		}
		jxNoErr(t, r)
	})

	t.Run("string refuses an object or an array", func(t *testing.T) {
		r := jxReader(t, `{"o":{},"a":[]}`)
		r.String("o")
		jxShape(t, r.Err(), `"o" must be text, was an object`)

		r = jxReader(t, `{"o":{},"a":[]}`)
		r.String("a")
		jxShape(t, r.Err(), `"a" must be text, was an array`)
	})

	t.Run("a value the parser never produces is still described by its type", func(t *testing.T) {
		o := jsonx.NewObject()
		o.Set("k", 5)
		r := jsonx.NewReader(o)
		r.String("k")
		jxShape(t, r.Err(), `"k" must be text, was int`)
	})

	t.Run("optString tells an absent field from an empty one", func(t *testing.T) {
		r := jxReader(t, `{"empty":"","nil":null}`)
		if s, ok := r.OptString("empty"); s != "" || !ok {
			t.Errorf("empty = %q, %v", s, ok)
		}
		if _, ok := r.OptString("nil"); ok {
			t.Error("null is present")
		}
		if _, ok := r.OptString("absent"); ok {
			t.Error("absent is present")
		}
	})

	t.Run("decimal reads numbers and numeric strings", func(t *testing.T) {
		r := jxReader(t, `{"n":12.50,"s":"12.50","padded":" 3 ","exp":"1e2","nil":null}`)

		for key, want := range map[string]string{"n": "12.50", "s": "12.50", "padded": "3"} {
			d := r.Decimal(key)
			if d == nil {
				t.Fatalf("Decimal(%q) = nil", key)
			}
			jxIsDecimal(t, *d, want)
		}
		if d := r.Decimal("exp"); d == nil || d.Cmp(jxDec("100")) != 0 {
			t.Errorf("exp = %v", d)
		}
		if r.Decimal("nil") != nil || r.Decimal("absent") != nil {
			t.Error("null or absent answered a decimal")
		}
		jxNoErr(t, r)
	})

	t.Run("decimal refuses non-numeric text", func(t *testing.T) {
		r := jxReader(t, `{"s":"abc"}`)
		if r.Decimal("s") != nil {
			t.Error("answered a decimal")
		}
		jxShape(t, r.Err(), `"s" must be a number, was "abc"`)
	})

	t.Run("blank text is not a number, and is described as text", func(t *testing.T) {
		r := jxReader(t, `{"s":"  ","empty":""}`)
		r.Decimal("s")
		jxShape(t, r.Err(), `"s" must be a number, was text`)
		r = jxReader(t, `{"s":"  ","empty":""}`)
		r.Decimal("empty")
		jxShape(t, r.Err(), "")
	})

	t.Run("a no-break space is not blank, as in Java", func(t *testing.T) {
		for text, message := range map[string]string{
			`{"s":"\u00a0"}`:        "\"s\" must be a number, was \"\u00a0\"",
			`{"s":"\u2007"}`:        "\"s\" must be a number, was \"\u2007\"",
			`{"s":"\u202f"}`:        "\"s\" must be a number, was \"\u202f\"",
			`{"s":"\u2028"}`:        `"s" must be a number, was text`,
			`{"s":"\u2003"}`:        `"s" must be a number, was text`,
			`{"s":"\u001c\u000b "}`: `"s" must be a number, was text`,
		} {
			r := jxReader(t, text)
			r.Decimal("s")
			jxShape(t, r.Err(), message)
		}
	})

	t.Run("decimal refuses the wrong shape", func(t *testing.T) {
		for key, message := range map[string]string{
			"b": `"b" must be a number, was a boolean`,
			"o": `"o" must be a number, was an object`,
			"a": `"a" must be a number, was an array`,
		} {
			r := jxReader(t, `{"b":true,"o":{},"a":[1]}`)
			r.Decimal(key)
			jxShape(t, r.Err(), message)
		}
	})

	t.Run("integer reads numbers and numeric strings", func(t *testing.T) {
		r := jxReader(t, `{"n":42,"s":"2016","whole":42.0,"exp":1E+3,"neg":-7,"nil":null}`)
		for key, want := range map[string]int{"n": 42, "s": 2016, "whole": 42, "exp": 1000, "neg": -7} {
			if got := r.Int(key); got == nil || *got != want {
				t.Errorf("Int(%q) = %v, want %d", key, got, want)
			}
		}
		if r.Int("nil") != nil || r.Int("absent") != nil {
			t.Error("null or absent answered an int")
		}
		jxNoErr(t, r)
	})

	t.Run("a fractional or out-of-range integer is refused, not truncated", func(t *testing.T) {
		text := `{"frac":4.5,"big":3000000000,"str":"1.5"}`
		for key, message := range map[string]string{
			"frac": `"frac" must be an integer, was 4.5`,
			"big":  `"big" must be an integer, was 3000000000`,
			"str":  `"str" must be an integer, was 1.5`,
		} {
			r := jxReader(t, text)
			if r.Int(key) != nil {
				t.Errorf("Int(%q) answered a value", key)
			}
			jxShape(t, r.Err(), message)
		}
	})

	t.Run("integer refuses the wrong shape", func(t *testing.T) {
		r := jxReader(t, `{"k":"x"}`)
		r.Int("k")
		jxShape(t, r.Err(), `"k" must be a number, was "x"`)
		r = jxReader(t, `{"k":[]}`)
		r.Int("k")
		jxShape(t, r.Err(), "")
	})

	t.Run("integer with a fallback answers it where absent or null", func(t *testing.T) {
		r := jxReader(t, `{"n":5,"nil":null,"zero":0}`)
		if got := r.IntOr("n", 9); got != 5 {
			t.Errorf("n = %d", got)
		}
		if got := r.IntOr("zero", 9); got != 0 {
			t.Errorf("zero = %d", got)
		}
		if got := r.IntOr("nil", 9); got != 9 {
			t.Errorf("nil = %d", got)
		}
		if got := r.IntOr("absent", -1); got != -1 {
			t.Errorf("absent = %d", got)
		}
		jxNoErr(t, r)
	})

	t.Run("integer with a fallback still refuses a malformed value", func(t *testing.T) {
		r := jxReader(t, `{"k":1.5}`)
		if got := r.IntOr("k", 0); got != 0 {
			t.Errorf("k = %d", got)
		}
		jxShape(t, r.Err(), `"k" must be an integer, was 1.5`)
	})

	t.Run("bool reads booleans and the strings true and false", func(t *testing.T) {
		r := jxReader(t, `{"t":true,"f":false,"st":"true","sf":"false","ST":"TRUE","Sf":"False","nil":null}`)
		for key, want := range map[string]bool{"t": true, "f": false, "st": true, "sf": false, "ST": true, "Sf": false} {
			if got := r.Bool(key); got == nil || *got != want {
				t.Errorf("Bool(%q) = %v, want %v", key, got, want)
			}
		}
		if r.Bool("nil") != nil || r.Bool("absent") != nil {
			t.Error("null or absent answered a bool")
		}
		jxNoErr(t, r)
	})

	t.Run("bool refuses anything else", func(t *testing.T) {
		for key, message := range map[string]string{
			"yes":   `"yes" must be a boolean, was text`,
			"one":   `"one" must be a boolean, was a number`,
			"o":     `"o" must be a boolean, was an object`,
			"empty": `"empty" must be a boolean, was text`,
		} {
			r := jxReader(t, `{"yes":"yes","one":1,"o":{},"empty":""}`)
			if r.Bool(key) != nil {
				t.Errorf("Bool(%q) answered a value", key)
			}
			jxShape(t, r.Err(), message)
		}
	})

	t.Run("flag defaults to false", func(t *testing.T) {
		r := jxReader(t, `{"t":true,"f":false,"st":"true","nil":null}`)
		if !r.Flag("t") || !r.Flag("st") || r.Flag("f") || r.Flag("nil") || r.Flag("absent") {
			t.Error("a flag read wrongly")
		}
		jxNoErr(t, r)
	})

	t.Run("flag still refuses a malformed value", func(t *testing.T) {
		r := jxReader(t, `{"success":"maybe"}`)
		if r.Flag("success") {
			t.Error("answered true")
		}
		jxShape(t, r.Err(), `"success" must be a boolean, was text`)
	})

	t.Run("enumValue goes through fromWire", func(t *testing.T) {
		r := jxReader(t, `{"k":"hello","n":5}`)
		upper, ok := jsonx.Enum(r, "k", strings.ToUpper)
		if upper != "HELLO" || !ok {
			t.Errorf("k = %q, %v", upper, ok)
		}
		coerced, ok := jsonx.Enum(r, "n", func(s string) string { return "got " + s })
		if coerced != "got 5" || !ok {
			t.Errorf("n = %q, %v", coerced, ok)
		}
	})

	t.Run("fromWire is not consulted for an absent or null field", func(t *testing.T) {
		calls := 0
		r := jxReader(t, `{"nil":null}`)
		for _, key := range []string{"nil", "absent"} {
			v, ok := jsonx.Enum(r, key, func(string) int { calls++; return 7 })
			if v != 0 || ok {
				t.Errorf("%s = %d, %v", key, v, ok)
			}
		}
		if calls != 0 {
			t.Errorf("fromWire called %d times", calls)
		}
	})

	t.Run("enumValue refuses an object", func(t *testing.T) {
		r := jxReader(t, `{"k":{}}`)
		_, ok := jsonx.Enum(r, "k", func(s string) string { return s })
		if ok {
			t.Error("answered present")
		}
		jxShape(t, r.Err(), `"k" must be text, was an object`)
	})

	t.Run("object reads a nested object", func(t *testing.T) {
		r := jxReader(t, `{"o":{"a":1},"nil":null}`)
		o := r.Raw("o")
		if o == nil {
			t.Fatal("no object")
		}
		jxKeys(t, o, "a")
		if r.Raw("nil") != nil || r.Raw("absent") != nil {
			t.Error("null or absent answered an object")
		}
		jxNoErr(t, r)
	})

	t.Run("object refuses anything but an object", func(t *testing.T) {
		for key, message := range map[string]string{
			"s": `"s" must be an object, was text`,
			"a": `"a" must be an object, was an array`,
			"n": `"n" must be an object, was a number`,
		} {
			r := jxReader(t, `{"s":"x","a":[],"n":1}`)
			if r.Raw(key) != nil {
				t.Errorf("Raw(%q) answered an object", key)
			}
			jxShape(t, r.Err(), message)
		}
	})

	t.Run("object with a reader applies it only to a present object", func(t *testing.T) {
		calls := 0
		r := jxReader(t, `{"o":{"a":"x"},"nil":null}`)
		read := func(n *jsonx.Reader) string { calls++; return n.String("a") }

		got := jsonx.Nested(r, "o", read)
		if got == nil || *got != "x" {
			t.Errorf("o = %v", got)
		}
		if jsonx.Nested(r, "nil", read) != nil || jsonx.Nested(r, "absent", read) != nil {
			t.Error("null or absent answered a value")
		}
		if calls != 1 {
			t.Errorf("reader called %d times", calls)
		}
		jxNoErr(t, r)
	})

	t.Run("nested refuses a non-object without calling the reader", func(t *testing.T) {
		r := jxReader(t, `{"o":[]}`)
		if jsonx.Nested(r, "o", func(*jsonx.Reader) int { t.Error("called"); return 0 }) != nil {
			t.Error("answered a value")
		}
		jxShape(t, r.Err(), `"o" must be an object, was an array`)
	})

	t.Run("a shape error in a nested reader reaches every reader above it", func(t *testing.T) {
		root := jxReader(t, `{"o":{"p":{"n":"x"}},"q":{"n":"y"}}`)
		var inner *jsonx.Reader
		jsonx.Nested(root, "o", func(o *jsonx.Reader) int {
			jsonx.Nested(o, "p", func(p *jsonx.Reader) int {
				inner = p
				p.Decimal("n")
				return 0
			})
			if o.Err() == nil {
				t.Error("the middle reader did not see the error")
			}
			return 0
		})
		jxShape(t, root.Err(), `"n" must be a number, was "x"`)
		jxShape(t, inner.Err(), `"n" must be a number, was "x"`)

		// A later error does not displace the first.
		jsonx.Nested(root, "q", func(q *jsonx.Reader) int { q.Decimal("n"); return 0 })
		jxShape(t, root.Err(), `"n" must be a number, was "x"`)
	})

	t.Run("list reads each element through the reader", func(t *testing.T) {
		r := jxReader(t, `{"l":[{"a":"1"},{"a":"2"}],"empty":[]}`)

		got := jsonx.Items(r, "l", func(m *jsonx.Reader) string { return m.String("a") })
		if !reflect.DeepEqual(got, []string{"1", "2"}) {
			t.Errorf("l = %#v", got)
		}
		empty := jsonx.Items(r, "empty", func(m *jsonx.Reader) int { return 1 })
		if empty == nil || len(empty) != 0 {
			t.Errorf("empty = %#v", empty)
		}
		jxNoErr(t, r)
	})

	t.Run("list is nil where absent or null", func(t *testing.T) {
		r := jxReader(t, `{"nil":null}`)
		if jsonx.Items(r, "nil", func(*jsonx.Reader) int { return 1 }) != nil ||
			jsonx.Items(r, "absent", func(*jsonx.Reader) int { return 1 }) != nil {
			t.Error("answered a list")
		}
		jxNoErr(t, r)
	})

	t.Run("list refuses a non-array", func(t *testing.T) {
		for key, message := range map[string]string{
			"s": `"s" must be an array, was text`,
			"o": `"o" must be an array, was an object`,
		} {
			r := jxReader(t, `{"s":"x","o":{}}`)
			if jsonx.Items(r, key, func(*jsonx.Reader) int { return 1 }) != nil {
				t.Errorf("Items(%q) answered a list", key)
			}
			jxShape(t, r.Err(), message)
		}
	})

	t.Run("list refuses an element that is not an object", func(t *testing.T) {
		for text, message := range map[string]string{
			`{"l":[{},"x"]}`: `"l[]" must be an object, was text`,
			`{"l":[[]]}`:     `"l[]" must be an object, was an array`,
		} {
			r := jxReader(t, text)
			if jsonx.Items(r, "l", func(*jsonx.Reader) int { return 1 }) != nil {
				t.Error("answered a list")
			}
			jxShape(t, r.Err(), message)
		}
	})

	t.Run("list refuses a null element as a shape error", func(t *testing.T) {
		r := jxReader(t, `{"l":[null]}`)
		jsonx.Items(r, "l", func(*jsonx.Reader) int { return 1 })
		jxShape(t, r.Err(), `"l[]" must be an object, was null`)
	})

	t.Run("list carries an element's own shape error up", func(t *testing.T) {
		r := jxReader(t, `{"l":[{"a":"1"},{"a":{}}]}`)
		jsonx.Items(r, "l", func(m *jsonx.Reader) string { return m.String("a") })
		jxShape(t, r.Err(), `"a" must be text, was an object`)
	})

	t.Run("objectMap reads each value", func(t *testing.T) {
		r := jxReader(t, `{"m":{"z":{"a":"1"},"b":{"a":"2"}}}`)

		got := jsonx.ObjectMap(r, "m", func(v *jsonx.Reader) string { return v.String("a") })

		if !reflect.DeepEqual(got, map[string]string{"z": "1", "b": "2"}) {
			t.Errorf("m = %#v", got)
		}
		jxKeys(t, r.Raw("m"), "z", "b")
	})

	t.Run("objectMap is nil where absent and empty where empty", func(t *testing.T) {
		r := jxReader(t, `{"nil":null,"m":{}}`)
		id := func(v *jsonx.Reader) *jsonx.Object { return v.Object() }

		if jsonx.ObjectMap(r, "nil", id) != nil || jsonx.ObjectMap(r, "absent", id) != nil {
			t.Error("answered a map")
		}
		if m := jsonx.ObjectMap(r, "m", id); m == nil || len(m) != 0 {
			t.Errorf("m = %#v", m)
		}
		jxNoErr(t, r)
	})

	t.Run("objectMap refuses a value that is not an object", func(t *testing.T) {
		for text, message := range map[string]string{
			`{"m":{"k":"x"}}`: `"m.k" must be an object, was text`,
			`{"m":{"k":[]}}`:  `"m.k" must be an object, was an array`,
		} {
			r := jxReader(t, text)
			if jsonx.ObjectMap(r, "m", func(v *jsonx.Reader) int { return 1 }) != nil {
				t.Error("answered a map")
			}
			jxShape(t, r.Err(), message)
		}
	})

	t.Run("objectMap refuses a non-object container", func(t *testing.T) {
		r := jxReader(t, `{"m":[]}`)
		jsonx.ObjectMap(r, "m", func(v *jsonx.Reader) int { return 1 })
		jxShape(t, r.Err(), `"m" must be an object, was an array`)
	})

	t.Run("objectMap refuses a null value as a shape error", func(t *testing.T) {
		r := jxReader(t, `{"m":{"k":null}}`)
		jsonx.ObjectMap(r, "m", func(v *jsonx.Reader) int { return 1 })
		jxShape(t, r.Err(), `"m.k" must be an object, was null`)
	})

	t.Run("objectMap carries a member's own shape error up", func(t *testing.T) {
		r := jxReader(t, `{"m":{"k":{"a":[]}}}`)
		jsonx.ObjectMap(r, "m", func(v *jsonx.Reader) string { return v.String("a") })
		jxShape(t, r.Err(), `"a" must be text, was an array`)
	})

	t.Run("stringMap renders scalars as text", func(t *testing.T) {
		r := jxReader(t, `{"m":{"z":"s","n":1.50,"t":true,"nil":null}}`)

		got := r.StringMap("m")

		want := map[string]string{"z": "s", "n": "1.50", "t": "true", "nil": ""}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("m = %#v, want %#v", got, want)
		}
		jxNoErr(t, r)
	})

	t.Run("stringMap is nil where absent", func(t *testing.T) {
		if jxReader(t, `{"nil":null}`).StringMap("nil") != nil || jxReader(t, `{}`).StringMap("m") != nil {
			t.Error("answered a map")
		}
	})

	t.Run("stringMap refuses a nested value or container", func(t *testing.T) {
		r := jxReader(t, `{"m":{"k":{}}}`)
		if r.StringMap("m") != nil {
			t.Error("answered a map")
		}
		jxShape(t, r.Err(), `"k" must be text, was an object`)

		r = jxReader(t, `{"m":"x"}`)
		r.StringMap("m")
		jxShape(t, r.Err(), `"m" must be an object, was text`)
	})

	t.Run("rawObject passes the parsed values through", func(t *testing.T) {
		r := jxReader(t, `{"x":{"s":"a","n":1,"b":false,"l":[1],"o":{"i":2}}}`)

		raw := r.Raw("x")

		if v, _ := raw.Get("s"); v != "a" {
			t.Errorf("s = %#v", v)
		}
		n, _ := raw.Get("n")
		jxIsDecimal(t, n, "1")
		if v, _ := raw.Get("b"); v != false {
			t.Errorf("b = %#v", v)
		}
		l, _ := raw.Get("l")
		if items := l.([]any); len(items) != 1 {
			t.Errorf("l = %#v", l)
		} else {
			jxIsDecimal(t, items[0], "1")
		}
		o, _ := raw.Get("o")
		i, _ := o.(*jsonx.Object).Get("i")
		jxIsDecimal(t, i, "2")
		if r.Raw("absent") != nil {
			t.Error("absent answered an object")
		}
		jxNoErr(t, r)
	})

	t.Run("rawObject refuses a non-object", func(t *testing.T) {
		r := jxReader(t, `{"x":[]}`)
		if r.Raw("x") != nil {
			t.Error("answered an object")
		}
		jxShape(t, r.Err(), `"x" must be an object, was an array`)
	})

	t.Run("amount is always a plain decimal string", func(t *testing.T) {
		if jsonx.Amount(nil) != nil {
			t.Error("nil amount is not nil")
		}
		for in, want := range map[string]string{"12.50": "12.50", "1E+2": "100", "0": "0"} {
			d := jxDec(in)
			if got := jsonx.Amount(&d); got != want {
				t.Errorf("Amount(%s) = %#v, want %q", in, got, want)
			}
		}
		d := jxDec("12.50")
		if got := jxWrite(t, jsonx.Amount(&d)); got != `"12.50"` {
			t.Errorf("a written amount = %s", got)
		}
	})

	t.Run("exceptions carry their messages", func(t *testing.T) {
		syntax := &jsonx.SyntaxError{Message: "boom", Offset: 7}
		shape := &jsonx.ShapeError{Message: "odd"}

		var err error = syntax
		if err.Error() != "boom" || syntax.Offset != 7 {
			t.Errorf("syntax = %v at %d", err, syntax.Offset)
		}
		err = shape
		if err.Error() != "odd" {
			t.Errorf("shape = %v", err)
		}
	})

	t.Run("the accessors never mutate the document they read", func(t *testing.T) {
		o := jxObj(t, `{"a":{"b":1},"l":[{}]}`)
		before := o.Keys()
		l, _ := o.Get("l")
		list := append([]any(nil), l.([]any)...)
		r := jsonx.NewReader(o)

		r.Raw("a")
		jsonx.Items(r, "l", func(m *jsonx.Reader) *jsonx.Object { return m.Object() })

		jxKeys(t, o, before...)
		after, _ := o.Get("l")
		if !reflect.DeepEqual(after.([]any), list) {
			t.Error("the list changed")
		}
	})
}
