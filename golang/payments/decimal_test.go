package payments_test

import (
	"fmt"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func TestParseDecimalGrammar(t *testing.T) {
	legal := []struct {
		text  string
		plain string
		scale int
		sign  int
	}{
		{"19.99", "19.99", 2, 1},
		{"0", "0", 0, 0},
		{"-5", "-5", 0, -1},
		{"+5", "5", 0, 1},
		{".5", "0.5", 1, 1},
		{"5.", "5", 0, 1},
		{"-.5", "-0.5", 1, -1},
		{"-0.05", "-0.05", 2, -1},
		{"0.00", "0.00", 2, 0},
		{"007", "7", 0, 1},
		{"9.99E+2", "999", 0, 1},
		{"9.99e2", "999", 0, 1},
		{"1E+2", "100", -2, 1},
		{"1E2", "100", -2, 1},
		{"1e-2", "0.01", 2, 1},
		{"-1.5E-3", "-0.0015", 4, -1},
		{"12345678901234567890.123456789", "12345678901234567890.123456789", 9, 1},
	}
	for _, c := range legal {
		coreRun(t, fmt.Sprintf("reads %q", c.text), func(t *testing.T) {
			d := coreMust(payments.ParseDecimal(c.text))
			coreEqual(t, "String", d.String(), c.plain)
			coreEqual(t, "Scale", d.Scale(), c.scale)
			coreEqual(t, "Sign", d.Sign(), c.sign)
		})
	}

	illegal := []string{
		"", "abc", "1e", "1E+", "1e++2", "1e+-2", "1e5.5", "e5", ".", "-", "+", "-.", " 1", "1 ", "1.2.3",
		"--5", "+-5", "1,5", "1_000", "0x10", "1e99999999999", "٣", "NaN", "Infinity",
	}
	for _, text := range illegal {
		coreRun(t, fmt.Sprintf("rejects %q", text), func(t *testing.T) {
			_, err := payments.ParseDecimal(text)
			coreRefusesField(t, err, "amount")
		})
	}
}

func TestDecimalString(t *testing.T) {
	cases := []struct {
		name     string
		decimal  payments.Decimal
		expected string
	}{
		{"the zero value renders as 0", payments.Decimal{}, "0"},
		{"a whole number at scale zero", payments.DecimalFromInt(42), "42"},
		{"a negative whole number", payments.DecimalFromInt(-42), "-42"},
		{"a positive scale places the point", payments.DecimalFromUnscaled(1999, 2), "19.99"},
		{"a scale longer than the digits pads with leading zeros", payments.DecimalFromUnscaled(5, 3), "0.005"},
		{"a negative value with a long scale keeps its sign", payments.DecimalFromUnscaled(-5, 3), "-0.005"},
		{"a scale equal to the digit count gives a leading 0.", payments.DecimalFromUnscaled(123, 3), "0.123"},
		{"a zero keeps its trailing zeros", payments.DecimalFromUnscaled(0, 2), "0.00"},
		{"a negative scale is written out in full", payments.DecimalFromUnscaled(12, -3), "12000"},
		{"a negative scale on a negative value", payments.DecimalFromUnscaled(-12, -1), "-120"},
		{"a zero at negative scale is plain 0", payments.DecimalFromUnscaled(0, -3), "0"},
		{"leading zeros in the input are not kept", payments.MustDecimal("0007.50"), "7.50"},
		{"scientific input is rendered plain", payments.MustDecimal("9.99E+2"), "999"},
		{"a tiny exponent is rendered plain", payments.MustDecimal("1E-8"), "0.00000001"},
	}
	for _, c := range cases {
		coreRun(t, c.name, func(t *testing.T) {
			coreEqual(t, "String", c.decimal.String(), c.expected)
		})
	}
}

func TestDecimalComparison(t *testing.T) {
	coreRun(t, "the same number at two scales compares equal but is not Equal", func(t *testing.T) {
		a, b := payments.MustDecimal("9.99"), payments.MustDecimal("9.990")
		coreEqual(t, "Cmp", a.Cmp(b), 0)
		coreEqual(t, "Cmp reversed", b.Cmp(a), 0)
		coreEqual(t, "Equal", a.Equal(b), false)
		coreEqual(t, "Equal reversed", b.Equal(a), false)
	})
	coreRun(t, "the same number at the same scale is Equal", func(t *testing.T) {
		a, b := payments.MustDecimal("9.99"), payments.DecimalFromUnscaled(999, 2)
		coreEqual(t, "Equal", a.Equal(b), true)
		coreEqual(t, "Cmp", a.Cmp(b), 0)
	})
	coreRun(t, "Cmp orders by value", func(t *testing.T) {
		small, large := payments.MustDecimal("1.5"), payments.MustDecimal("2")
		coreEqual(t, "small vs large", small.Cmp(large), -1)
		coreEqual(t, "large vs small", large.Cmp(small), 1)
	})
	coreRun(t, "Cmp orders across scales", func(t *testing.T) {
		coreEqual(t, "1.10 vs 1.1", payments.MustDecimal("1.10").Cmp(payments.MustDecimal("1.1")), 0)
		coreEqual(t, "1.11 vs 1.1", payments.MustDecimal("1.11").Cmp(payments.MustDecimal("1.1")), 1)
		coreEqual(t, "1.1 vs 1.11", payments.MustDecimal("1.1").Cmp(payments.MustDecimal("1.11")), -1)
	})
	coreRun(t, "Cmp orders negative numbers", func(t *testing.T) {
		coreEqual(t, "-2 vs -1", payments.MustDecimal("-2").Cmp(payments.MustDecimal("-1")), -1)
		coreEqual(t, "-1 vs 1", payments.MustDecimal("-1").Cmp(payments.MustDecimal("1")), -1)
	})
	coreRun(t, "a negative scale compares by value and differs in Equal", func(t *testing.T) {
		a, b := payments.MustDecimal("1E+2"), payments.MustDecimal("100")
		coreEqual(t, "Cmp", a.Cmp(b), 0)
		coreEqual(t, "Equal", a.Equal(b), false)
		coreEqual(t, "Cmp reversed", b.Cmp(a), 0)
	})
	coreRun(t, "zero at scale 2 compares equal to the zero value but is not Equal", func(t *testing.T) {
		zero := payments.Decimal{}
		scaled := payments.MustDecimal("0.00")
		coreEqual(t, "Cmp", zero.Cmp(scaled), 0)
		coreEqual(t, "Equal", zero.Equal(scaled), false)
		coreEqual(t, "Equal to parsed 0", zero.Equal(payments.MustDecimal("0")), true)
	})
}

func TestDecimalIntExact(t *testing.T) {
	cases := []struct {
		text string
		want int
		ok   bool
	}{
		{"5", 5, true},
		{"-7", -7, true},
		{"5.00", 5, true},
		{"-7.0", -7, true},
		{"1E+2", 100, true},
		{"5.5", 0, false},
		{"-5.5", 0, false},
		{"0.001", 0, false},
		{"2147483647", 2147483647, true},
		{"-2147483648", -2147483648, true},
		{"2147483648", 0, false},
		{"-2147483649", 0, false},
		{"99999999999999999999999", 0, false},
		{"1E+30", 0, false},
	}
	for _, c := range cases {
		coreRun(t, fmt.Sprintf("%s -> %d, %v", c.text, c.want, c.ok), func(t *testing.T) {
			got, ok := payments.MustDecimal(c.text).IntExact()
			coreEqual(t, "ok", ok, c.ok)
			coreEqual(t, "value", got, c.want)
		})
	}
	coreRun(t, "the zero value is 0", func(t *testing.T) {
		got, ok := payments.Decimal{}.IntExact()
		coreEqual(t, "ok", ok, true)
		coreEqual(t, "value", got, 0)
	})
}

func TestDecimalZeroValue(t *testing.T) {
	zero := payments.Decimal{}
	coreRun(t, "is the number 0 at scale 0", func(t *testing.T) {
		coreEqual(t, "Scale", zero.Scale(), 0)
		coreEqual(t, "Sign", zero.Sign(), 0)
		coreEqual(t, "IsZero", zero.IsZero(), true)
		coreEqual(t, "String", zero.String(), "0")
	})
	coreRun(t, "is Equal to an explicit 0", func(t *testing.T) {
		coreEqual(t, "Equal DecimalFromInt(0)", zero.Equal(payments.DecimalFromInt(0)), true)
	})
	coreRun(t, "IsZero holds at any scale", func(t *testing.T) {
		coreEqual(t, "0.00", payments.MustDecimal("0.00").IsZero(), true)
		coreEqual(t, "0E+3", payments.MustDecimal("0E+3").IsZero(), true)
		coreEqual(t, "0.01", payments.MustDecimal("0.01").IsZero(), false)
	})
}

func TestDecimalConstructors(t *testing.T) {
	coreRun(t, "MustDecimal panics on text that is not a number", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("MustDecimal(\"abc\") did not panic")
			}
		}()
		payments.MustDecimal("abc")
	})
	coreRun(t, "DecimalFromInt is the number at scale 0", func(t *testing.T) {
		d := payments.DecimalFromInt(-12)
		coreEqual(t, "String", d.String(), "-12")
		coreEqual(t, "Scale", d.Scale(), 0)
	})
	coreRun(t, "DecimalFromUnscaled divides by ten to the scale", func(t *testing.T) {
		d := payments.DecimalFromUnscaled(1999, 2)
		coreEqual(t, "String", d.String(), "19.99")
		coreEqual(t, "Scale", d.Scale(), 2)
	})
	coreRun(t, "GoString names the value for failure output", func(t *testing.T) {
		coreEqual(t, "%#v", fmt.Sprintf("%#v", payments.MustDecimal("1.50")), `payments.MustDecimal("1.50")`)
	})
}
