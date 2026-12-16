package payments

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// Decimal is an arbitrary-precision decimal number that remembers its scale, the Go counterpart of Java's
// BigDecimal as this library uses it.
//
// The scale is part of the value: "9.99" and "9.990" are equal as numbers ([Decimal.Cmp] is 0) but are not
// [Decimal.Equal], exactly as BigDecimal.compareTo and BigDecimal.equals differ. That matters on the wire,
// where an amount is transmitted at the scale it was given. The zero Decimal is the number 0 at scale 0.
type Decimal struct {
	unscaled *big.Int
	scale    int32
}

// ParseDecimal reads the grammar BigDecimal's string constructor reads: an optional sign, digits with an
// optional point, and an optional exponent, so "19.99", "-5", ".5" and "9.99E+2" are all legal. Surrounding
// whitespace is not.
func ParseDecimal(text string) (Decimal, error) {
	bad := func() (Decimal, error) {
		return Decimal{}, invalid("amount", "not a decimal number: %q", text)
	}
	s := text
	mantissa, exponent := s, ""
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		mantissa, exponent = s[:i], s[i+1:]
		if exponent == "" {
			return bad()
		}
	}
	sign := ""
	if mantissa != "" && (mantissa[0] == '+' || mantissa[0] == '-') {
		if mantissa[0] == '-' {
			sign = "-"
		}
		mantissa = mantissa[1:]
	}
	intPart, fracPart, hasPoint := strings.Cut(mantissa, ".")
	if intPart == "" && fracPart == "" {
		return bad()
	}
	if hasPoint && strings.Contains(fracPart, ".") {
		return bad()
	}
	for _, part := range []string{intPart, fracPart} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return bad()
			}
		}
	}
	scale := int64(len(fracPart))
	if exponent != "" {
		e := exponent
		plus := e[0] == '+'
		if plus {
			e = e[1:]
		}
		n, err := strconv.ParseInt(e, 10, 32)
		if err != nil || e == "" || e[0] == '+' || (plus && e[0] == '-') {
			return bad()
		}
		scale -= n
	}
	digits := intPart + fracPart
	value, ok := new(big.Int).SetString(sign+digits, 10)
	if !ok {
		return bad()
	}
	return Decimal{unscaled: value, scale: int32(scale)}, nil
}

// MustDecimal is [ParseDecimal] for a literal known to be valid; it panics otherwise.
func MustDecimal(text string) Decimal {
	d, err := ParseDecimal(text)
	if err != nil {
		panic(err)
	}
	return d
}

// DecimalFromInt is the whole number n at scale 0.
func DecimalFromInt(n int64) Decimal {
	return Decimal{unscaled: big.NewInt(n)}
}

// DecimalFromUnscaled is unscaled / 10^scale, so (1999, 2) is 19.99.
func DecimalFromUnscaled(unscaled int64, scale int) Decimal {
	return Decimal{unscaled: big.NewInt(unscaled), scale: int32(scale)}
}

func (d Decimal) value() *big.Int {
	if d.unscaled == nil {
		return new(big.Int)
	}
	return d.unscaled
}

// Scale is the number of digits after the decimal point; negative when the number has been written with a
// positive exponent ("1E+2" has scale -2).
func (d Decimal) Scale() int { return int(d.scale) }

// Sign is -1, 0 or +1.
func (d Decimal) Sign() int { return d.value().Sign() }

// IsZero reports whether the number is 0 at any scale.
func (d Decimal) IsZero() bool { return d.Sign() == 0 }

// String is the plain decimal rendering, never scientific notation: 9.99E+2 is "999". This is
// BigDecimal.toPlainString, and the form every provider modelled here transmits.
func (d Decimal) String() string {
	v := d.value()
	if d.scale == 0 {
		return v.String()
	}
	if d.scale < 0 {
		if v.Sign() == 0 {
			return "0"
		}
		return v.String() + strings.Repeat("0", int(-d.scale))
	}
	neg := v.Sign() < 0
	digits := new(big.Int).Abs(v).String()
	scale := int(d.scale)
	if len(digits) <= scale {
		digits = strings.Repeat("0", scale-len(digits)+1) + digits
	}
	out := digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	if neg {
		out = "-" + out
	}
	return out
}

// Cmp compares as numbers, ignoring scale (BigDecimal.compareTo): -1, 0 or +1.
func (d Decimal) Cmp(other Decimal) int {
	a, b := new(big.Int).Set(d.value()), new(big.Int).Set(other.value())
	switch {
	case d.scale < other.scale:
		a.Mul(a, pow10(int(other.scale-d.scale)))
	case d.scale > other.scale:
		b.Mul(b, pow10(int(d.scale-other.scale)))
	}
	return a.Cmp(b)
}

// Equal is BigDecimal.equals: the same number at the same scale.
func (d Decimal) Equal(other Decimal) bool {
	return d.scale == other.scale && d.value().Cmp(other.value()) == 0
}

// IntExact is the number as an int, and false when it has a fractional part or does not fit.
func (d Decimal) IntExact() (int, bool) {
	v := new(big.Int).Set(d.value())
	if d.scale > 0 {
		q, r := new(big.Int).QuoRem(v, pow10(int(d.scale)), new(big.Int))
		if r.Sign() != 0 {
			return 0, false
		}
		v = q
	} else if d.scale < 0 {
		v.Mul(v, pow10(int(-d.scale)))
	}
	if !v.IsInt64() {
		return 0, false
	}
	n := v.Int64()
	if n < -1<<31 || n > 1<<31-1 {
		return 0, false
	}
	return int(n), true
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

// GoString renders the value for %#v in test failures.
func (d Decimal) GoString() string { return fmt.Sprintf("payments.MustDecimal(%q)", d.String()) }
