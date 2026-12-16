package payments

// Money is an amount and the currency it is denominated in.
//
// Amount is a [Decimal] and Currency an ISO 4217 alphabetic code, at every point of this SPI, because the
// providers behind it disagree with each other and with themselves. Converting is an adapter's job, done once
// where the resource is known, rather than a caller's job done differently at every call site.
//
// No arithmetic lives here. Adding two amounts, prorating one or converting between currencies are all
// decisions with a product's consequences, and a convenient Plus would be making them silently.
type Money struct {
	// Amount may be zero or negative: a refund and a credit are both real.
	Amount Decimal
	// Currency is an ISO 4217 alphabetic code in upper case, e.g. EUR, MKD.
	Currency string
}

// NewMoney refuses a currency that is not three upper-case ASCII letters.
func NewMoney(amount Decimal, currency string) (Money, error) {
	m := Money{Amount: amount, Currency: currency}
	return m, m.Validate()
}

// Validate applies the same refusal as [NewMoney] to a Money built as a literal.
func (m Money) Validate() error {
	if !isISO4217Alphabetic(m.Currency) {
		return invalid("currency", "currency must be a three-letter ISO 4217 code in upper case, got %q", m.Currency)
	}
	return nil
}

// MoneyOf parses amount as a plain decimal string.
func MoneyOf(amount, currency string) (Money, error) {
	d, err := ParseDecimal(amount)
	if err != nil {
		return Money{}, err
	}
	return NewMoney(d, currency)
}

// MoneyOfMinorUnits expresses minorUnits in major units: 1999 with exponent 2 is 19.99.
//
// The exponent is a parameter rather than looked up from the currency because a provider states which exponent
// ITS integers use, and that is what has to be undone.
func MoneyOfMinorUnits(minorUnits int64, exponent int, currency string) (Money, error) {
	if exponent < 0 {
		return Money{}, invalid("exponent", "exponent must not be negative, got %d", exponent)
	}
	return NewMoney(DecimalFromUnscaled(minorUnits, exponent), currency)
}

// AmountString is the amount as a plain decimal string, which is what every provider modelled here transmits.
func (m Money) AmountString() string { return m.Amount.String() }

// Equal is Java's record equality: the same amount at the same scale, in the same currency.
func (m Money) Equal(other Money) bool {
	return m.Currency == other.Currency && m.Amount.Equal(other.Amount)
}

func (m Money) String() string { return m.Amount.String() + " " + m.Currency }

func isISO4217Alphabetic(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if currency[i] < 'A' || currency[i] > 'Z' {
			return false
		}
	}
	return true
}
