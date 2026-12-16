package bankart

import "github.com/blagojsk/payments/golang/payments"

// Customer is the customer data attached to a transaction. This is Bankart's own twenty-nine-field customer, not
// [payments.Customer].
//
// Every field is optional to the gateway, but supplying billing and shipping detail is what feeds the 3-D Secure 2
// frictionless flow; the docs' phrasing is to provide as much as you have. Twenty-nine optional fields is past
// the point where positional construction is readable, so use [NewCustomerBuilder] or name the fields.
type Customer struct {
	Identification    string
	FirstName         string
	LastName          string
	BirthDate         string
	Gender            string
	BillingAddress1   string
	BillingAddress2   string
	BillingCity       string
	BillingPostcode   string
	BillingState      string
	BillingCountry    string
	BillingPhone      string
	ShippingFirstName string
	ShippingLastName  string
	ShippingCompany   string
	ShippingAddress1  string
	ShippingAddress2  string
	ShippingCity      string
	ShippingPostcode  string
	ShippingState     string
	ShippingCountry   string
	ShippingPhone     string
	Company           string
	Email             string
	EmailVerified     *bool
	IPAddress         string
	NationalID        string
	ExtraData         map[string]string
	PaymentData       *PaymentData
}

// CustomerBuilder assembles a [Customer] field by field.
type CustomerBuilder struct{ c Customer }

// NewCustomerBuilder starts a Customer with every field absent.
func NewCustomerBuilder() *CustomerBuilder { return &CustomerBuilder{} }

// Identification sets the merchant's own identifier for the customer.
func (b *CustomerBuilder) Identification(v string) *CustomerBuilder { b.c.Identification = v; return b }

// FirstName sets the customer's first name.
func (b *CustomerBuilder) FirstName(v string) *CustomerBuilder { b.c.FirstName = v; return b }

// LastName sets the customer's last name.
func (b *CustomerBuilder) LastName(v string) *CustomerBuilder { b.c.LastName = v; return b }

// BirthDate sets the customer's birth date.
func (b *CustomerBuilder) BirthDate(v string) *CustomerBuilder { b.c.BirthDate = v; return b }

// Gender sets the customer's gender.
func (b *CustomerBuilder) Gender(v string) *CustomerBuilder { b.c.Gender = v; return b }

// BillingAddress1 sets the first billing address line.
func (b *CustomerBuilder) BillingAddress1(v string) *CustomerBuilder {
	b.c.BillingAddress1 = v
	return b
}

// BillingAddress2 sets the second billing address line.
func (b *CustomerBuilder) BillingAddress2(v string) *CustomerBuilder {
	b.c.BillingAddress2 = v
	return b
}

// BillingCity sets the billing city.
func (b *CustomerBuilder) BillingCity(v string) *CustomerBuilder { b.c.BillingCity = v; return b }

// BillingPostcode sets the billing postcode.
func (b *CustomerBuilder) BillingPostcode(v string) *CustomerBuilder {
	b.c.BillingPostcode = v
	return b
}

// BillingState sets the billing state.
func (b *CustomerBuilder) BillingState(v string) *CustomerBuilder { b.c.BillingState = v; return b }

// BillingCountry sets the billing country.
func (b *CustomerBuilder) BillingCountry(v string) *CustomerBuilder { b.c.BillingCountry = v; return b }

// BillingPhone sets the billing phone number.
func (b *CustomerBuilder) BillingPhone(v string) *CustomerBuilder { b.c.BillingPhone = v; return b }

// ShippingFirstName sets the first name on the shipping address.
func (b *CustomerBuilder) ShippingFirstName(v string) *CustomerBuilder {
	b.c.ShippingFirstName = v
	return b
}

// ShippingLastName sets the last name on the shipping address.
func (b *CustomerBuilder) ShippingLastName(v string) *CustomerBuilder {
	b.c.ShippingLastName = v
	return b
}

// ShippingCompany sets the company on the shipping address.
func (b *CustomerBuilder) ShippingCompany(v string) *CustomerBuilder {
	b.c.ShippingCompany = v
	return b
}

// ShippingAddress1 sets the first shipping address line.
func (b *CustomerBuilder) ShippingAddress1(v string) *CustomerBuilder {
	b.c.ShippingAddress1 = v
	return b
}

// ShippingAddress2 sets the second shipping address line.
func (b *CustomerBuilder) ShippingAddress2(v string) *CustomerBuilder {
	b.c.ShippingAddress2 = v
	return b
}

// ShippingCity sets the shipping city.
func (b *CustomerBuilder) ShippingCity(v string) *CustomerBuilder { b.c.ShippingCity = v; return b }

// ShippingPostcode sets the shipping postcode.
func (b *CustomerBuilder) ShippingPostcode(v string) *CustomerBuilder {
	b.c.ShippingPostcode = v
	return b
}

// ShippingState sets the shipping state.
func (b *CustomerBuilder) ShippingState(v string) *CustomerBuilder { b.c.ShippingState = v; return b }

// ShippingCountry sets the shipping country.
func (b *CustomerBuilder) ShippingCountry(v string) *CustomerBuilder {
	b.c.ShippingCountry = v
	return b
}

// ShippingPhone sets the shipping phone number.
func (b *CustomerBuilder) ShippingPhone(v string) *CustomerBuilder { b.c.ShippingPhone = v; return b }

// Company sets the customer's company.
func (b *CustomerBuilder) Company(v string) *CustomerBuilder { b.c.Company = v; return b }

// Email sets the customer's email address.
func (b *CustomerBuilder) Email(v string) *CustomerBuilder { b.c.Email = v; return b }

// EmailVerified records whether the merchant has verified the email address.
func (b *CustomerBuilder) EmailVerified(v bool) *CustomerBuilder { b.c.EmailVerified = &v; return b }

// IPAddress sets the address the customer is connecting from.
func (b *CustomerBuilder) IPAddress(v string) *CustomerBuilder { b.c.IPAddress = v; return b }

// NationalID sets the customer's national identifier.
func (b *CustomerBuilder) NationalID(v string) *CustomerBuilder { b.c.NationalID = v; return b }

// ExtraData sets the free-form key/value pairs sent with the customer.
func (b *CustomerBuilder) ExtraData(v map[string]string) *CustomerBuilder {
	b.c.ExtraData = v
	return b
}

// PaymentData sets the server-to-server payment instrument.
func (b *CustomerBuilder) PaymentData(v PaymentData) *CustomerBuilder { b.c.PaymentData = &v; return b }

// Build returns the Customer. Nothing about a customer is mandatory, so it cannot fail.
func (b *CustomerBuilder) Build() Customer { return b.c }

// ThreeDSecureData is the 3-D Secure 2 request data.
//
// Only the fields a caller commonly sets are modelled. The gateway fills the rest from the transaction and
// customer data it already holds, and the docs list the remainder as optional enrichment for the frictionless
// flow.
type ThreeDSecureData struct {
	// ThreeDSecure is whether authentication is attempted; it is written as "3dsecure", a name no Go identifier
	// can carry.
	ThreeDSecure ThreeDSecureMode
	SchemeID     string
	// Channel is 01 app-based, 02 browser, 03 3DS-requestor-initiated.
	Channel string
	// AuthenticationIndicator is 01 payment, 02 recurring, 03 installment, 04 add card, 05 maintain card,
	// 06 EMV token ID&V.
	AuthenticationIndicator string
	// CardholderAuthenticationMethod is how the cardholder authenticated to the requestor (01..06).
	CardholderAuthenticationMethod string
	// CardholderAuthenticationDateTime is UTC, formatted "yyyy-MM-dd HH:mm".
	CardholderAuthenticationDateTime string
}

// NewThreeDSecureData asks for 3-D Secure in the given mode and leaves the enrichment fields to the gateway.
func NewThreeDSecureData(mode ThreeDSecureMode) ThreeDSecureData {
	return ThreeDSecureData{ThreeDSecure: mode}
}

// Schedule is a schedule started as part of a register, a debit-with-register or a preauthorize-with-register,
// rather than through /schedule/{apiKey}/start afterwards.
//
// Amount, currency, period length and period unit are all required here, which is the difference from
// [StartScheduleRequest]: the standalone endpoint may inherit them from the registration, the embedded object may
// not.
type Schedule struct {
	Amount   payments.Decimal
	Currency string
	// PeriodLength: the specification types this as an integer on the embedded object and as a number on
	// StartSchedule and UpdateSchedule, for the same field with the same meaning. The narrower of the two is used
	// in both places, since a fractional period has no meaning the docs describe.
	PeriodLength *int
	PeriodUnit   SchedulePeriodUnit
	// StartDateTime is a DateTimeZone, i.e. 2026-04-14T01:00:00+00:00.
	StartDateTime    string
	MerchantMetaData string
	CallbackURL      string
}

// ScheduleEvery is a schedule charging amount every periodLength units, starting when the gateway decides.
func ScheduleEvery(periodLength int, unit SchedulePeriodUnit, amount payments.Decimal, currency string) (Schedule, error) {
	s := Schedule{Amount: amount, Currency: currency, PeriodLength: &periodLength, PeriodUnit: unit}
	return s, s.Validate()
}

// StartingAt returns a copy that starts at startDateTime.
func (s Schedule) StartingAt(startDateTime string) Schedule {
	s.StartDateTime = startDateTime
	return s
}

// WithCallbackURL returns a copy that reports to callbackURL.
func (s Schedule) WithCallbackURL(callbackURL string) Schedule { s.CallbackURL = callbackURL; return s }

// WithMerchantMetaData returns a copy carrying merchantMetaData.
func (s Schedule) WithMerchantMetaData(merchantMetaData string) Schedule {
	s.MerchantMetaData = merchantMetaData
	return s
}

// Validate applies the refusals Java's constructor applies: currency, period length and unit are required, the
// amount has at most [MaxAmountScale] decimals, and the period length is not negative.
func (s Schedule) Validate() error {
	if err := payments.RequireText(s.Currency, "currency"); err != nil {
		return err
	}
	if s.PeriodLength == nil {
		return payments.InvalidArgument("periodLength", "periodLength must be set")
	}
	if s.PeriodUnit == "" || s.PeriodUnit == PeriodUnitUnknown {
		return payments.InvalidArgument("periodUnit", "periodUnit must be set")
	}
	if err := requireValidAmount(&s.Amount, "amount"); err != nil {
		return err
	}
	if *s.PeriodLength < 0 {
		return payments.InvalidArgument("periodLength", "periodLength must not be negative")
	}
	return nil
}

// PayByLink turns a transaction into a pay-by-link: instead of redirecting a customer who is present, the
// gateway issues a link that can be paid later.
//
// There is no pay-by-link endpoint. This travels embedded in a debit, preauthorize, register or payout, and the
// resulting link comes back as PayByLinkData.
type PayByLink struct {
	SendByEmail *bool
	// ExpirationInMinute is how long the link stays payable; the field is singular on the wire.
	ExpirationInMinute *int
}

// NewPayByLinkWithoutEmail is a link the merchant delivers itself.
func NewPayByLinkWithoutEmail(expirationInMinute *int) (PayByLink, error) {
	return newPayByLink(false, expirationInMinute)
}

// NewPayByLinkByEmail is a link the gateway emails to the customer on the transaction.
func NewPayByLinkByEmail(expirationInMinute *int) (PayByLink, error) {
	return newPayByLink(true, expirationInMinute)
}

func newPayByLink(sendByEmail bool, expirationInMinute *int) (PayByLink, error) {
	p := PayByLink{SendByEmail: &sendByEmail, ExpirationInMinute: expirationInMinute}
	return p, p.Validate()
}

// Validate refuses an expiration below one minute; an absent one is the gateway's default.
func (p PayByLink) Validate() error {
	if p.ExpirationInMinute != nil && *p.ExpirationInMinute < 1 {
		return payments.InvalidArgument("expirationInMinute", "expirationInMinute must be at least 1")
	}
	return nil
}

// PaymentData is payment instrument details supplied server-to-server.
//
// The API models this as a one-of; only SEPA direct debit (ibanData) is modelled here, because it is the one
// variant the docs sanction sending without PCI scope. Card data belongs in a transactionToken from payment.js,
// never in this object.
type PaymentData struct{ IBANData *IbanData }

// PaymentDataOfIBAN is payment data carrying SEPA mandate details.
func PaymentDataOfIBAN(ibanData IbanData) PaymentData { return PaymentData{IBANData: &ibanData} }

// IbanData is SEPA mandate details.
type IbanData struct {
	IBAN      string
	BIC       string
	MandateID string
	// MandateDate is YYYY-MM-DD.
	MandateDate string
}
