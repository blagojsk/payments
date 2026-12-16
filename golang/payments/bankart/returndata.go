package bankart

// ReturnData is what the gateway is willing to say about the instrument a transaction actually used.
//
// There are four variants, discriminated on the wire by _TYPE: [CardData] (cardData), [ReturnPhoneData]
// (phoneData), [ReturnIbanData] (ibanData) and [ReturnWalletData] (walletData). There is no fifth: SEPA is
// ibanData, and there is no un-suffixed "card". The set is the gateway's to change, not a consumer's to
// extend, so the interface is closed to this package. A variant this library has not modelled reads as nil; it
// never reads as the wrong variant.
type ReturnData interface {
	// Type is the _TYPE discriminator exactly as it arrived, e.g. "cardData".
	Type() string
	returnData()
}

// CardData is the card variant of returnData: what the gateway is willing to tell you about the instrument
// after the fact.
//
// Fingerprint is the stable per-card identifier, the thing to use for "have we seen this card before", since the
// PAN never reaches you.
type CardData struct {
	// Kind is the discriminator the gateway sends as _TYPE, e.g. "cardData". It is empty for a card read from a
	// flat body that carried none.
	Kind string
	// Brand is the card brand; on the wire it is the key "type", while the variant's own type is "_TYPE".
	Brand          string
	CardHolder     string
	ExpiryMonth    string
	ExpiryYear     string
	BinDigits      string
	FirstSixDigits string
	LastFourDigits string
	Fingerprint    string
	ThreeDSecure   string
	BinBrand       string
	BinBank        string
	BinType        string
	BinLevel       string
	BinCountry     string
}

// Type returns Kind.
func (c CardData) Type() string { return c.Kind }
func (CardData) returnData()    {}

// ReturnPhoneData is the phone variant of returnData: a carrier-billed payment.
type ReturnPhoneData struct {
	// Kind is the discriminator the gateway sends as _TYPE, i.e. "phoneData".
	Kind        string
	PhoneNumber string
	Country     string
	Operator    string
}

// Type returns Kind.
func (p ReturnPhoneData) Type() string { return p.Kind }
func (ReturnPhoneData) returnData()    {}

// ReturnIbanData is the IBAN variant of returnData: SEPA direct debit, after the fact.
//
// It is deliberately not [IbanData], which is the request side. What a merchant SENDS is four fields with no
// discriminator, nested under customer.paymentData.ibanData; what comes BACK is these eight, tagged _TYPE. Two
// schemas, two names; the specification keeps them separate too (IbanData and ReturnIbanData).
type ReturnIbanData struct {
	// Kind is the discriminator the gateway sends as _TYPE, i.e. "ibanData".
	Kind         string
	AccountOwner string
	IBAN         string
	BIC          string
	MandateID    string
	// MandateDate is a Date, i.e. 2026-04-14.
	MandateDate    string
	BankName       string
	BankBranchName string
	Country        string
}

// Type returns Kind.
func (i ReturnIbanData) Type() string { return i.Kind }
func (ReturnIbanData) returnData()    {}

// ReturnWalletData is the wallet variant of returnData: PayPal and the like.
type ReturnWalletData struct {
	// Kind is the discriminator the gateway sends as _TYPE, i.e. "walletData".
	Kind              string
	WalletReferenceID string
	WalletOwner       string
	WalletType        string
}

// Type returns Kind.
func (w ReturnWalletData) Type() string { return w.Kind }
func (ReturnWalletData) returnData()    {}
