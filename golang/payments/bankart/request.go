package bankart

import "github.com/blagojsk/payments/golang/payments"

// The request types are plain structs. Java refuses a bad request in the record's compact constructor; a Go
// struct literal bypasses any constructor, so each type has a Validate method applying the same refusals, and the
// client calls it before it signs and sends. The constructors and builders below call it too, so a request
// assembled through them is refused at the call that built it, where the caller can still see why, instead of
// minutes later as a gateway 1002.
//
// A text field left empty, a nil pointer and a nil map are all absent from the wire. An empty non-nil map is
// written as {}.

// PaymentRequest is the body of a debit or a preauthorize.
//
// One type serves both because the documented field lists are identical but for CaptureInMinutes, which
// preauthorize alone accepts; the client's Debit rejects a request that sets it rather than quietly sending a
// field the endpoint does not take.
//
// Set TransactionToken for a payment.js-tokenised card, ReferenceUUID for a charge against a previously
// registered instrument, or neither for a hosted-page checkout.
type PaymentRequest struct {
	MerchantTransactionID string
	Amount                payments.Decimal
	Currency              string
	SurchargeAmount       *payments.Decimal
	CaptureInMinutes      string
	AdditionalID1         string
	AdditionalID2         string
	ExtraData             map[string]string
	MerchantMetaData      string
	ReferenceUUID         string
	SuccessURL            string
	CancelURL             string
	ErrorURL              string
	CallbackURL           string
	TransactionToken      string
	Description           string
	WithRegister          *bool
	TransactionIndicator  TransactionIndicator
	Customer              *Customer
	ThreeDSecureData      *ThreeDSecureData
	Schedule              *Schedule
	PayByLink             *PayByLink
	Language              string
	IncludeTracing        *bool
}

// Validate refuses a blank merchantTransactionId or currency, an amount or surchargeAmount of more than
// [MaxAmountScale] decimals, and an invalid embedded Schedule or PayByLink.
func (r PaymentRequest) Validate() error {
	if err := payments.RequireText(r.MerchantTransactionID, "merchantTransactionId"); err != nil {
		return err
	}
	if err := payments.RequireText(r.Currency, "currency"); err != nil {
		return err
	}
	if err := requireValidAmount(&r.Amount, "amount"); err != nil {
		return err
	}
	if err := requireValidAmount(r.SurchargeAmount, "surchargeAmount"); err != nil {
		return err
	}
	return validateEmbedded(r.Schedule, r.PayByLink)
}

// validateEmbedded validates the optional Schedule and PayByLink a request carries, which Java validated when
// they were constructed.
func validateEmbedded(schedule *Schedule, payByLink *PayByLink) error {
	if schedule != nil {
		if err := schedule.Validate(); err != nil {
			return err
		}
	}
	if payByLink != nil {
		return payByLink.Validate()
	}
	return nil
}

// PaymentRequestBuilder assembles a [PaymentRequest]: the three mandatory fields up front, everything else
// through setters.
type PaymentRequestBuilder struct{ r PaymentRequest }

// NewPaymentRequestBuilder starts a PaymentRequest with its mandatory fields.
func NewPaymentRequestBuilder(merchantTransactionID string, amount payments.Decimal, currency string) *PaymentRequestBuilder {
	return &PaymentRequestBuilder{r: PaymentRequest{
		MerchantTransactionID: merchantTransactionID, Amount: amount, Currency: currency,
	}}
}

// SurchargeAmount sets the surcharge added to the amount.
func (b *PaymentRequestBuilder) SurchargeAmount(v payments.Decimal) *PaymentRequestBuilder {
	b.r.SurchargeAmount = &v
	return b
}

// CaptureInMinutes sets the delay after which a preauthorize is captured automatically.
func (b *PaymentRequestBuilder) CaptureInMinutes(v string) *PaymentRequestBuilder {
	b.r.CaptureInMinutes = v
	return b
}

// AdditionalID1 sets the first merchant-defined identifier.
func (b *PaymentRequestBuilder) AdditionalID1(v string) *PaymentRequestBuilder {
	b.r.AdditionalID1 = v
	return b
}

// AdditionalID2 sets the second merchant-defined identifier.
func (b *PaymentRequestBuilder) AdditionalID2(v string) *PaymentRequestBuilder {
	b.r.AdditionalID2 = v
	return b
}

// ExtraData sets the free-form key/value pairs sent with the transaction.
func (b *PaymentRequestBuilder) ExtraData(v map[string]string) *PaymentRequestBuilder {
	b.r.ExtraData = v
	return b
}

// MerchantMetaData sets the opaque text the gateway echoes back.
func (b *PaymentRequestBuilder) MerchantMetaData(v string) *PaymentRequestBuilder {
	b.r.MerchantMetaData = v
	return b
}

// ReferenceUUID sets the registered instrument to charge.
func (b *PaymentRequestBuilder) ReferenceUUID(v string) *PaymentRequestBuilder {
	b.r.ReferenceUUID = v
	return b
}

// SuccessURL sets where the customer lands after a successful payment.
func (b *PaymentRequestBuilder) SuccessURL(v string) *PaymentRequestBuilder {
	b.r.SuccessURL = v
	return b
}

// CancelURL sets where the customer lands after cancelling.
func (b *PaymentRequestBuilder) CancelURL(v string) *PaymentRequestBuilder {
	b.r.CancelURL = v
	return b
}

// ErrorURL sets where the customer lands after a failed payment.
func (b *PaymentRequestBuilder) ErrorURL(v string) *PaymentRequestBuilder {
	b.r.ErrorURL = v
	return b
}

// CallbackURL sets where the gateway posts its notification.
func (b *PaymentRequestBuilder) CallbackURL(v string) *PaymentRequestBuilder {
	b.r.CallbackURL = v
	return b
}

// RedirectURLs sets all four redirect targets at once, which is what a hosted-page checkout always needs.
func (b *PaymentRequestBuilder) RedirectURLs(success, cancel, errorURL, callback string) *PaymentRequestBuilder {
	b.r.SuccessURL, b.r.CancelURL, b.r.ErrorURL, b.r.CallbackURL = success, cancel, errorURL, callback
	return b
}

// TransactionToken sets the payment.js token of the card to charge.
func (b *PaymentRequestBuilder) TransactionToken(v string) *PaymentRequestBuilder {
	b.r.TransactionToken = v
	return b
}

// Description sets the text shown to the customer.
func (b *PaymentRequestBuilder) Description(v string) *PaymentRequestBuilder {
	b.r.Description = v
	return b
}

// WithRegister stores the instrument for later charges as part of this one.
func (b *PaymentRequestBuilder) WithRegister(v bool) *PaymentRequestBuilder {
	b.r.WithRegister = &v
	return b
}

// TransactionIndicator declares where the charge sits in a series.
func (b *PaymentRequestBuilder) TransactionIndicator(v TransactionIndicator) *PaymentRequestBuilder {
	b.r.TransactionIndicator = v
	return b
}

// Customer attaches the customer data.
func (b *PaymentRequestBuilder) Customer(v Customer) *PaymentRequestBuilder {
	b.r.Customer = &v
	return b
}

// ThreeDSecureData attaches the 3-D Secure request data.
func (b *PaymentRequestBuilder) ThreeDSecureData(v ThreeDSecureData) *PaymentRequestBuilder {
	b.r.ThreeDSecureData = &v
	return b
}

// Schedule attaches a schedule to start with the registration.
func (b *PaymentRequestBuilder) Schedule(v Schedule) *PaymentRequestBuilder {
	b.r.Schedule = &v
	return b
}

// PayByLink turns the transaction into a pay-by-link.
func (b *PaymentRequestBuilder) PayByLink(v PayByLink) *PaymentRequestBuilder {
	b.r.PayByLink = &v
	return b
}

// Language sets the language of the hosted page.
func (b *PaymentRequestBuilder) Language(v string) *PaymentRequestBuilder {
	b.r.Language = v
	return b
}

// IncludeTracing asks the gateway to include tracing detail in its answer.
func (b *PaymentRequestBuilder) IncludeTracing(v bool) *PaymentRequestBuilder {
	b.r.IncludeTracing = &v
	return b
}

// Build validates and returns the request.
func (b *PaymentRequestBuilder) Build() (PaymentRequest, error) { return b.r, b.r.Validate() }

// CaptureRequest completes a preauthorization. ReferenceUUID is the preauthorize's UUID.
//
// An amount below the authorized one is a partial capture where the adapter supports it; the remainder comes back
// in the response's extraData.remainingAmount.
type CaptureRequest struct {
	MerchantTransactionID string
	ReferenceUUID         string
	Amount                payments.Decimal
	Currency              string
	AdditionalID1         string
	AdditionalID2         string
	ExtraData             map[string]string
	MerchantMetaData      string
	Description           string
}

// NewCaptureRequest is a capture with only its mandatory fields.
func NewCaptureRequest(merchantTransactionID, referenceUUID string, amount payments.Decimal, currency string) (CaptureRequest, error) {
	r := CaptureRequest{
		MerchantTransactionID: merchantTransactionID, ReferenceUUID: referenceUUID, Amount: amount, Currency: currency,
	}
	return r, r.Validate()
}

// Validate refuses a blank merchantTransactionId, referenceUuid or currency, and an amount of more than
// [MaxAmountScale] decimals.
func (r CaptureRequest) Validate() error {
	return validateReferenced(r.MerchantTransactionID, r.ReferenceUUID, &r.Amount, r.Currency, true)
}

// validateReferenced is the check capture, refund and incremental authorization share: both identifiers and the
// currency are text, and the amount fits the gateway's precision. A void takes the same check with the amount and
// currency optional.
func validateReferenced(merchantTransactionID, referenceUUID string, amount *payments.Decimal, currency string, mandatory bool) error {
	if err := payments.RequireText(merchantTransactionID, "merchantTransactionId"); err != nil {
		return err
	}
	if err := payments.RequireText(referenceUUID, "referenceUuid"); err != nil {
		return err
	}
	if mandatory {
		if err := payments.RequireText(currency, "currency"); err != nil {
			return err
		}
	}
	return requireValidAmount(amount, "amount")
}

// VoidRequest cancels a preauthorization. Amount and currency are optional and only meaningful for a partial
// void, which not every adapter supports.
type VoidRequest struct {
	MerchantTransactionID string
	ReferenceUUID         string
	Amount                *payments.Decimal
	Currency              string
	AdditionalID1         string
	AdditionalID2         string
	ExtraData             map[string]string
	MerchantMetaData      string
}

// NewVoidRequest is a full void of the preauthorization referenceUUID.
func NewVoidRequest(merchantTransactionID, referenceUUID string) (VoidRequest, error) {
	r := VoidRequest{MerchantTransactionID: merchantTransactionID, ReferenceUUID: referenceUUID}
	return r, r.Validate()
}

// Validate refuses a blank merchantTransactionId or referenceUuid, and an amount of more than [MaxAmountScale]
// decimals.
func (r VoidRequest) Validate() error {
	return validateReferenced(r.MerchantTransactionID, r.ReferenceUUID, r.Amount, r.Currency, false)
}

// RefundRequest reverses a debit or a capture, in full or in part. ReferenceUUID is that transaction's UUID.
type RefundRequest struct {
	MerchantTransactionID string
	ReferenceUUID         string
	Amount                payments.Decimal
	Currency              string
	AdditionalID1         string
	AdditionalID2         string
	ExtraData             map[string]string
	MerchantMetaData      string
	CallbackURL           string
	TransactionToken      string
	Description           string
}

// NewRefundRequest is a refund with only its mandatory fields.
func NewRefundRequest(merchantTransactionID, referenceUUID string, amount payments.Decimal, currency string) (RefundRequest, error) {
	r := RefundRequest{
		MerchantTransactionID: merchantTransactionID, ReferenceUUID: referenceUUID, Amount: amount, Currency: currency,
	}
	return r, r.Validate()
}

// Validate refuses a blank merchantTransactionId, referenceUuid or currency, and an amount of more than
// [MaxAmountScale] decimals.
func (r RefundRequest) Validate() error {
	return validateReferenced(r.MerchantTransactionID, r.ReferenceUUID, &r.Amount, r.Currency, true)
}

// PayoutRequest credits the customer's account.
//
// The destination comes from either a ReferenceUUID (a stored instrument) or a TransactionToken; the docs require
// at least one, which Validate enforces rather than leaving to a round trip.
type PayoutRequest struct {
	MerchantTransactionID string
	Amount                payments.Decimal
	Currency              string
	ReferenceUUID         string
	TransactionToken      string
	AdditionalID1         string
	AdditionalID2         string
	ExtraData             map[string]string
	MerchantMetaData      string
	CallbackURL           string
	Description           string
	Customer              *Customer
	PayByLink             *PayByLink
}

// NewPayoutRequestToReference is a payout to the stored instrument referenceUUID.
func NewPayoutRequestToReference(merchantTransactionID, referenceUUID string, amount payments.Decimal, currency string) (PayoutRequest, error) {
	r := PayoutRequest{
		MerchantTransactionID: merchantTransactionID, Amount: amount, Currency: currency, ReferenceUUID: referenceUUID,
	}
	return r, r.Validate()
}

// Validate refuses a blank merchantTransactionId or currency, an amount of more than [MaxAmountScale] decimals, a
// payout with neither referenceUuid nor transactionToken, and an invalid embedded PayByLink.
func (r PayoutRequest) Validate() error {
	if err := payments.RequireText(r.MerchantTransactionID, "merchantTransactionId"); err != nil {
		return err
	}
	if err := payments.RequireText(r.Currency, "currency"); err != nil {
		return err
	}
	if err := requireValidAmount(&r.Amount, "amount"); err != nil {
		return err
	}
	if payments.RequireText(r.ReferenceUUID, "referenceUuid") != nil &&
		payments.RequireText(r.TransactionToken, "transactionToken") != nil {
		return payments.InvalidArgument("referenceUuid", "a payout needs either referenceUuid or transactionToken")
	}
	return validateEmbedded(nil, r.PayByLink)
}

// RegisterRequest stores a customer's payment instrument without charging it. The resulting uuid is what later
// debits pass as ReferenceUUID.
//
// The alternative is a debit carrying WithRegister, which charges and stores in one step.
type RegisterRequest struct {
	MerchantTransactionID string
	AdditionalID1         string
	AdditionalID2         string
	ExtraData             map[string]string
	MerchantMetaData      string
	SuccessURL            string
	CancelURL             string
	ErrorURL              string
	CallbackURL           string
	TransactionToken      string
	Description           string
	Customer              *Customer
	ThreeDSecureData      *ThreeDSecureData
	Schedule              *Schedule
	PayByLink             *PayByLink
	Language              string
}

// Validate refuses a blank merchantTransactionId and an invalid embedded Schedule or PayByLink.
func (r RegisterRequest) Validate() error {
	if err := payments.RequireText(r.MerchantTransactionID, "merchantTransactionId"); err != nil {
		return err
	}
	return validateEmbedded(r.Schedule, r.PayByLink)
}

// RegisterRequestBuilder assembles a [RegisterRequest].
type RegisterRequestBuilder struct{ r RegisterRequest }

// NewRegisterRequestBuilder starts a RegisterRequest with its mandatory merchantTransactionId.
func NewRegisterRequestBuilder(merchantTransactionID string) *RegisterRequestBuilder {
	return &RegisterRequestBuilder{r: RegisterRequest{MerchantTransactionID: merchantTransactionID}}
}

// AdditionalID1 sets the first merchant-defined identifier.
func (b *RegisterRequestBuilder) AdditionalID1(v string) *RegisterRequestBuilder {
	b.r.AdditionalID1 = v
	return b
}

// AdditionalID2 sets the second merchant-defined identifier.
func (b *RegisterRequestBuilder) AdditionalID2(v string) *RegisterRequestBuilder {
	b.r.AdditionalID2 = v
	return b
}

// ExtraData sets the free-form key/value pairs sent with the transaction.
func (b *RegisterRequestBuilder) ExtraData(v map[string]string) *RegisterRequestBuilder {
	b.r.ExtraData = v
	return b
}

// MerchantMetaData sets the opaque text the gateway echoes back.
func (b *RegisterRequestBuilder) MerchantMetaData(v string) *RegisterRequestBuilder {
	b.r.MerchantMetaData = v
	return b
}

// SuccessURL sets where the customer lands after a successful registration.
func (b *RegisterRequestBuilder) SuccessURL(v string) *RegisterRequestBuilder {
	b.r.SuccessURL = v
	return b
}

// CancelURL sets where the customer lands after cancelling.
func (b *RegisterRequestBuilder) CancelURL(v string) *RegisterRequestBuilder {
	b.r.CancelURL = v
	return b
}

// ErrorURL sets where the customer lands after a failed registration.
func (b *RegisterRequestBuilder) ErrorURL(v string) *RegisterRequestBuilder {
	b.r.ErrorURL = v
	return b
}

// CallbackURL sets where the gateway posts its notification.
func (b *RegisterRequestBuilder) CallbackURL(v string) *RegisterRequestBuilder {
	b.r.CallbackURL = v
	return b
}

// RedirectURLs sets all four redirect targets at once.
func (b *RegisterRequestBuilder) RedirectURLs(success, cancel, errorURL, callback string) *RegisterRequestBuilder {
	b.r.SuccessURL, b.r.CancelURL, b.r.ErrorURL, b.r.CallbackURL = success, cancel, errorURL, callback
	return b
}

// TransactionToken sets the payment.js token of the card to store.
func (b *RegisterRequestBuilder) TransactionToken(v string) *RegisterRequestBuilder {
	b.r.TransactionToken = v
	return b
}

// Description sets the text shown to the customer.
func (b *RegisterRequestBuilder) Description(v string) *RegisterRequestBuilder {
	b.r.Description = v
	return b
}

// Customer attaches the customer data.
func (b *RegisterRequestBuilder) Customer(v Customer) *RegisterRequestBuilder {
	b.r.Customer = &v
	return b
}

// ThreeDSecureData attaches the 3-D Secure request data.
func (b *RegisterRequestBuilder) ThreeDSecureData(v ThreeDSecureData) *RegisterRequestBuilder {
	b.r.ThreeDSecureData = &v
	return b
}

// Schedule attaches a schedule to start with the registration.
func (b *RegisterRequestBuilder) Schedule(v Schedule) *RegisterRequestBuilder {
	b.r.Schedule = &v
	return b
}

// PayByLink turns the registration into a pay-by-link.
func (b *RegisterRequestBuilder) PayByLink(v PayByLink) *RegisterRequestBuilder {
	b.r.PayByLink = &v
	return b
}

// Language sets the language of the hosted page.
func (b *RegisterRequestBuilder) Language(v string) *RegisterRequestBuilder {
	b.r.Language = v
	return b
}

// Build validates and returns the request.
func (b *RegisterRequestBuilder) Build() (RegisterRequest, error) { return b.r, b.r.Validate() }

// DeregisterRequest deletes a stored instrument. ReferenceUUID is the UUID of the register,
// debit-with-register or preauthorize-with-register that created it.
type DeregisterRequest struct {
	MerchantTransactionID string
	ReferenceUUID         string
	TokenType             TokenType
	AdditionalID1         string
	AdditionalID2         string
	ExtraData             map[string]string
	MerchantMetaData      string
}

// NewDeregisterRequest removes whatever the registration referenceUUID stored.
func NewDeregisterRequest(merchantTransactionID, referenceUUID string) (DeregisterRequest, error) {
	r := DeregisterRequest{MerchantTransactionID: merchantTransactionID, ReferenceUUID: referenceUUID}
	return r, r.Validate()
}

// Validate refuses a blank merchantTransactionId or referenceUuid.
func (r DeregisterRequest) Validate() error {
	return validateReferenced(r.MerchantTransactionID, r.ReferenceUUID, nil, "", false)
}

// IncrementalAuthorizationRequest raises or prolongs an authorization already taken by a preauthorize.
//
// ReferenceUUID is that preauthorize's UUID. The amount is the INCREMENT, not the new total: the scheme treats
// this as an additional authorization on the same instrument, which is why it carries a MerchantTransactionID of
// its own.
type IncrementalAuthorizationRequest struct {
	MerchantTransactionID              string
	ReferenceUUID                      string
	Amount                             payments.Decimal
	Currency                           string
	AdditionalID1                      string
	AdditionalID2                      string
	ReferenceSchemeLifecycleIdentifier string
	ExtraData                          map[string]string
	MerchantMetaData                   string
	SuccessURL                         string
	CancelURL                          string
	ErrorURL                           string
	CallbackURL                        string
	Description                        string
	TransactionIndicator               TransactionIndicator
	Language                           string
}

// NewIncrementalAuthorizationRequest is an increment with only its mandatory fields.
func NewIncrementalAuthorizationRequest(merchantTransactionID, referenceUUID string, amount payments.Decimal, currency string) (IncrementalAuthorizationRequest, error) {
	r := IncrementalAuthorizationRequest{
		MerchantTransactionID: merchantTransactionID, ReferenceUUID: referenceUUID, Amount: amount, Currency: currency,
	}
	return r, r.Validate()
}

// Validate refuses a blank merchantTransactionId, referenceUuid or currency, and an amount of more than
// [MaxAmountScale] decimals.
func (r IncrementalAuthorizationRequest) Validate() error {
	return validateReferenced(r.MerchantTransactionID, r.ReferenceUUID, &r.Amount, r.Currency, true)
}

// IncrementalAuthorizationRequestBuilder assembles an [IncrementalAuthorizationRequest].
type IncrementalAuthorizationRequestBuilder struct {
	r IncrementalAuthorizationRequest
}

// NewIncrementalAuthorizationRequestBuilder starts a request with its mandatory fields.
func NewIncrementalAuthorizationRequestBuilder(merchantTransactionID, referenceUUID string, amount payments.Decimal, currency string) *IncrementalAuthorizationRequestBuilder {
	return &IncrementalAuthorizationRequestBuilder{r: IncrementalAuthorizationRequest{
		MerchantTransactionID: merchantTransactionID, ReferenceUUID: referenceUUID, Amount: amount, Currency: currency,
	}}
}

// AdditionalID1 sets the first merchant-defined identifier.
func (b *IncrementalAuthorizationRequestBuilder) AdditionalID1(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.AdditionalID1 = v
	return b
}

// AdditionalID2 sets the second merchant-defined identifier.
func (b *IncrementalAuthorizationRequestBuilder) AdditionalID2(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.AdditionalID2 = v
	return b
}

// ReferenceSchemeLifecycleIdentifier sets the scheme's identifier for the authorization's lifecycle.
func (b *IncrementalAuthorizationRequestBuilder) ReferenceSchemeLifecycleIdentifier(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.ReferenceSchemeLifecycleIdentifier = v
	return b
}

// ExtraData sets the free-form key/value pairs sent with the transaction.
func (b *IncrementalAuthorizationRequestBuilder) ExtraData(v map[string]string) *IncrementalAuthorizationRequestBuilder {
	b.r.ExtraData = v
	return b
}

// MerchantMetaData sets the opaque text the gateway echoes back.
func (b *IncrementalAuthorizationRequestBuilder) MerchantMetaData(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.MerchantMetaData = v
	return b
}

// SuccessURL sets where the customer lands after a successful authorization.
func (b *IncrementalAuthorizationRequestBuilder) SuccessURL(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.SuccessURL = v
	return b
}

// CancelURL sets where the customer lands after cancelling.
func (b *IncrementalAuthorizationRequestBuilder) CancelURL(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.CancelURL = v
	return b
}

// ErrorURL sets where the customer lands after a failed authorization.
func (b *IncrementalAuthorizationRequestBuilder) ErrorURL(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.ErrorURL = v
	return b
}

// CallbackURL sets where the gateway posts its notification.
func (b *IncrementalAuthorizationRequestBuilder) CallbackURL(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.CallbackURL = v
	return b
}

// RedirectURLs sets all four redirect targets at once.
func (b *IncrementalAuthorizationRequestBuilder) RedirectURLs(success, cancel, errorURL, callback string) *IncrementalAuthorizationRequestBuilder {
	b.r.SuccessURL, b.r.CancelURL, b.r.ErrorURL, b.r.CallbackURL = success, cancel, errorURL, callback
	return b
}

// Description sets the text shown to the customer.
func (b *IncrementalAuthorizationRequestBuilder) Description(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.Description = v
	return b
}

// TransactionIndicator declares where the charge sits in a series.
func (b *IncrementalAuthorizationRequestBuilder) TransactionIndicator(v TransactionIndicator) *IncrementalAuthorizationRequestBuilder {
	b.r.TransactionIndicator = v
	return b
}

// Language sets the language of the hosted page.
func (b *IncrementalAuthorizationRequestBuilder) Language(v string) *IncrementalAuthorizationRequestBuilder {
	b.r.Language = v
	return b
}

// Build validates and returns the request.
func (b *IncrementalAuthorizationRequestBuilder) Build() (IncrementalAuthorizationRequest, error) {
	return b.r, b.r.Validate()
}

// StartScheduleRequest starts a schedule against an instrument that is already registered.
//
// RegistrationUUID is the UUID of a register, debit-with-register or preauthorize-with-register transaction, and
// is the only required field: amount, currency and cadence are optional here because the gateway can take them
// from the registration, which is the difference from the embedded [Schedule]. StartDateTime is a DateTimeZone,
// i.e. 2026-04-14T01:00:00+00:00.
type StartScheduleRequest struct {
	RegistrationUUID string
	Amount           *payments.Decimal
	Currency         string
	PeriodLength     *int
	PeriodUnit       SchedulePeriodUnit
	StartDateTime    string
	MerchantMetaData string
	CallbackURL      string
}

// Validate refuses a blank registrationUuid and an amount of more than [MaxAmountScale] decimals.
func (r StartScheduleRequest) Validate() error {
	if err := payments.RequireText(r.RegistrationUUID, "registrationUuid"); err != nil {
		return err
	}
	return requireValidAmount(r.Amount, "amount")
}

// StartScheduleRequestBuilder assembles a [StartScheduleRequest].
type StartScheduleRequestBuilder struct{ r StartScheduleRequest }

// NewStartScheduleRequestBuilder starts a request for the registration registrationUUID.
func NewStartScheduleRequestBuilder(registrationUUID string) *StartScheduleRequestBuilder {
	return &StartScheduleRequestBuilder{r: StartScheduleRequest{RegistrationUUID: registrationUUID}}
}

// Amount sets the amount charged each period.
func (b *StartScheduleRequestBuilder) Amount(v payments.Decimal) *StartScheduleRequestBuilder {
	b.r.Amount = &v
	return b
}

// Currency sets the currency of the amount.
func (b *StartScheduleRequestBuilder) Currency(v string) *StartScheduleRequestBuilder {
	b.r.Currency = v
	return b
}

// PeriodLength sets how many period units pass between charges.
func (b *StartScheduleRequestBuilder) PeriodLength(v int) *StartScheduleRequestBuilder {
	b.r.PeriodLength = &v
	return b
}

// PeriodUnit sets the unit of the period.
func (b *StartScheduleRequestBuilder) PeriodUnit(v SchedulePeriodUnit) *StartScheduleRequestBuilder {
	b.r.PeriodUnit = v
	return b
}

// StartDateTime sets when the first charge falls.
func (b *StartScheduleRequestBuilder) StartDateTime(v string) *StartScheduleRequestBuilder {
	b.r.StartDateTime = v
	return b
}

// MerchantMetaData sets the opaque text the gateway echoes back.
func (b *StartScheduleRequestBuilder) MerchantMetaData(v string) *StartScheduleRequestBuilder {
	b.r.MerchantMetaData = v
	return b
}

// CallbackURL sets where the gateway posts its notification.
func (b *StartScheduleRequestBuilder) CallbackURL(v string) *StartScheduleRequestBuilder {
	b.r.CallbackURL = v
	return b
}

// Every sets amount and cadence together, which is how the docs' own example sends them.
func (b *StartScheduleRequestBuilder) Every(periodLength int, periodUnit SchedulePeriodUnit, amount payments.Decimal, currency string) *StartScheduleRequestBuilder {
	b.r.PeriodLength, b.r.PeriodUnit, b.r.Amount, b.r.Currency = &periodLength, periodUnit, &amount, currency
	return b
}

// Build validates and returns the request.
func (b *StartScheduleRequestBuilder) Build() (StartScheduleRequest, error) {
	return b.r, b.r.Validate()
}

// UpdateScheduleRequest changes a running schedule in place: its price, its cadence, or the instrument behind it.
//
// Every field is optional, including RegistrationUUID: the docs' own example body is {"amount": "9.99"} and
// nothing else. Whatever is absent is left as it was, which is what makes this the only way to reprice a
// subscription without cancelling and recreating it.
type UpdateScheduleRequest struct {
	RegistrationUUID string
	Amount           *payments.Decimal
	Currency         string
	PeriodLength     *int
	PeriodUnit       SchedulePeriodUnit
	StartDateTime    string
	MerchantMetaData string
	CallbackURL      string
}

// UpdateScheduleRequestOfAmount reprices the schedule and changes nothing else.
func UpdateScheduleRequestOfAmount(amount payments.Decimal) (UpdateScheduleRequest, error) {
	r := UpdateScheduleRequest{Amount: &amount}
	return r, r.Validate()
}

// Validate refuses an amount of more than [MaxAmountScale] decimals.
func (r UpdateScheduleRequest) Validate() error { return requireValidAmount(r.Amount, "amount") }

// UpdateScheduleRequestBuilder assembles an [UpdateScheduleRequest].
type UpdateScheduleRequestBuilder struct{ r UpdateScheduleRequest }

// NewUpdateScheduleRequestBuilder starts a request that changes nothing.
func NewUpdateScheduleRequestBuilder() *UpdateScheduleRequestBuilder {
	return &UpdateScheduleRequestBuilder{}
}

// RegistrationUUID sets the instrument the schedule charges.
func (b *UpdateScheduleRequestBuilder) RegistrationUUID(v string) *UpdateScheduleRequestBuilder {
	b.r.RegistrationUUID = v
	return b
}

// Amount sets the amount charged each period.
func (b *UpdateScheduleRequestBuilder) Amount(v payments.Decimal) *UpdateScheduleRequestBuilder {
	b.r.Amount = &v
	return b
}

// Currency sets the currency of the amount.
func (b *UpdateScheduleRequestBuilder) Currency(v string) *UpdateScheduleRequestBuilder {
	b.r.Currency = v
	return b
}

// PeriodLength sets how many period units pass between charges.
func (b *UpdateScheduleRequestBuilder) PeriodLength(v int) *UpdateScheduleRequestBuilder {
	b.r.PeriodLength = &v
	return b
}

// PeriodUnit sets the unit of the period.
func (b *UpdateScheduleRequestBuilder) PeriodUnit(v SchedulePeriodUnit) *UpdateScheduleRequestBuilder {
	b.r.PeriodUnit = v
	return b
}

// StartDateTime sets when the next charge falls.
func (b *UpdateScheduleRequestBuilder) StartDateTime(v string) *UpdateScheduleRequestBuilder {
	b.r.StartDateTime = v
	return b
}

// MerchantMetaData sets the opaque text the gateway echoes back.
func (b *UpdateScheduleRequestBuilder) MerchantMetaData(v string) *UpdateScheduleRequestBuilder {
	b.r.MerchantMetaData = v
	return b
}

// CallbackURL sets where the gateway posts its notification.
func (b *UpdateScheduleRequestBuilder) CallbackURL(v string) *UpdateScheduleRequestBuilder {
	b.r.CallbackURL = v
	return b
}

// Build validates and returns the request.
func (b *UpdateScheduleRequestBuilder) Build() (UpdateScheduleRequest, error) {
	return b.r, b.r.Validate()
}

// ContinueScheduleRequest resumes a paused schedule, naming the date the next charge is to fall on.
//
// ContinueDateTime is required, so resuming is always a decision about when: there is no "carry on from wherever
// you left off". It is a DateTimeZone, i.e. 2026-04-14T01:00:00+00:00.
type ContinueScheduleRequest struct{ ContinueDateTime string }

// NewContinueScheduleRequest resumes the schedule so that its next charge falls at continueDateTime.
func NewContinueScheduleRequest(continueDateTime string) (ContinueScheduleRequest, error) {
	r := ContinueScheduleRequest{ContinueDateTime: continueDateTime}
	return r, r.Validate()
}

// Validate refuses a blank continueDateTime.
func (r ContinueScheduleRequest) Validate() error {
	return payments.RequireText(r.ContinueDateTime, "continueDateTime")
}

// OptionsRequest asks an adapter for a list it publishes: the banks behind an online-banking method, typically.
//
// There is no identifier in the body. What is being asked for is the optionsName PATH segment, and Parameters is a
// free-form bag whose accepted keys are the adapter's business, not the API's: the schema types it as a bare
// object with nothing inside. Values are string, bool, int, [payments.Decimal] or nested maps and slices of the
// same.
type OptionsRequest struct{ Parameters map[string]any }

// OptionsRequestEmpty is a request with no parameters at all, which is what an adapter that needs none expects. It
// is written as {"parameters":{}}.
func OptionsRequestEmpty() OptionsRequest { return OptionsRequest{Parameters: map[string]any{}} }

// OptionsRequestOf is a request carrying parameters. A nil map leaves the body as {}.
func OptionsRequestOf(parameters map[string]any) OptionsRequest {
	return OptionsRequest{Parameters: parameters}
}

// Validate accepts every OptionsRequest; the parameters are the adapter's business.
func (OptionsRequest) Validate() error { return nil }
