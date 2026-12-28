package bankart

import (
	"strings"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
)

// The response types below are what the Java library calls records. A field the document left out, or sent as
// JSON null, is the zero value: "" for text and enums, nil for numbers, booleans, nested objects and the raw
// ExtraData. Go cannot tell an absent string from an empty one, so the two collapse; and the Java compact
// constructors that turned a null list or map into an empty one are dropped, because ranging over nil is
// ranging over empty.

// TransactionResponse is the gateway's synchronous answer to any transaction call.
//
// One shape covers every operation: the docs publish the same response table under debit, capture, void,
// refund, register, deregister and payout alike.
//
// For a redirect flow this is not the outcome. The docs are emphatic: "For the final result you should only
// trust the notification, NOT the back redirection."
type TransactionResponse struct {
	Success           bool
	UUID              string
	PurchaseID        string
	ReturnType        ReturnType
	RedirectType      RedirectType
	RedirectURL       string
	RedirectQRCode    string
	HTMLContent       string
	PaymentDescriptor string
	PaymentMethod     string
	// ReturnData is the instrument used, or nil when the response named none or one this library does not model.
	ReturnData ReturnData
	// ScheduleData is present when the request started a schedule, or when this charge belongs to one.
	ScheduleData *ScheduleData
	// ExtraData is the gateway's own pass-through object, in document order; remainingAmount appears here after a
	// partial capture or refund. Nil when absent.
	ExtraData *jsonx.Object
	Errors    []TransactionError
}

// CardData is the instrument as a card, when that is what it was. It is false for iban, phone, wallet or nothing.
func (r TransactionResponse) CardData() (CardData, bool) { return cardOf(r.ReturnData) }

// IsError reports whether the gateway answered ERROR or did not report success. Only ReturnType [ReturnError] is a
// decline; any other answer without success leaves the outcome unknown.
func (r TransactionResponse) IsError() bool { return r.ReturnType == ReturnError || !r.Success }

// IsRedirect reports whether the customer has to be sent to RedirectURL.
func (r TransactionResponse) IsRedirect() bool { return r.ReturnType == ReturnRedirect }

// RemainingAmount is extraData.remainingAmount as text, and whether it was there.
func (r TransactionResponse) RemainingAmount() (string, bool) {
	return extraText(r.ExtraData, "remainingAmount")
}

// StatusResponse is the answer to a status lookup by UUID or by merchant transaction ID.
//
// This is the recovery path when a call times out: the transaction may exist even though no response arrived,
// and asking by merchantTransactionId settles it without risking a double charge.
//
// Success reports whether the LOOKUP worked; TransactionStatus reports what happened to the money. A
// found-but-failed transaction is Success = true with TransactionStatus = ERROR.
type StatusResponse struct {
	Success               bool
	TransactionStatus     string
	UUID                  string
	ReferenceUUID         string
	MerchantTransactionID string
	PurchaseID            string
	TransactionType       TransactionType
	PaymentMethod         string
	Amount                *payments.Decimal
	Currency              string
	Customer              *Customer
	ReturnData            ReturnData
	// Schedules are the schedules this transaction belongs to, keyed by the gateway. A map rather than the single
	// ScheduleData a transaction response and a notification carry; the specification gives no meaning for the
	// keys, so they are passed through untouched.
	Schedules     map[string]ScheduleData
	PayByLinkData *PayByLinkData
	ExtraData     *jsonx.Object
	// MerchantMetaData is the metadata the merchant sent with the request, echoed.
	MerchantMetaData string
	Errors           []StatusError
}

// CardData is the instrument as a card, when that is what it was. It is false for iban, phone, wallet or nothing.
func (r StatusResponse) CardData() (CardData, bool) { return cardOf(r.ReturnData) }

// ScheduleResponse is the answer to every one of the six schedule operations: start, update, get, pause,
// continue and cancel all share this one shape.
//
// Three of its fields are here in defiance of the declared schema, which is worth stating because a stricter
// reading would drop exactly the information a failure needs:
//
//   - ErrorMessage and ErrorCode are not declared on ScheduleResponse, and the schema closes itself with
//     additionalProperties: false, yet every error example in the specification sends both (7040, an unknown schedule
//     for the connector; 7070, a schedule status that does not allow the operation). The examples are the
//     reproducible behaviour, so they win.
//   - RegistrationUUID is likewise undeclared: the schema names the field registrationId, and every example sends
//     registrationUuid. Both are read, and [ScheduleResponse.Registration] answers with whichever arrived, so a
//     caller never has to know which spelling its connector uses.
type ScheduleResponse struct {
	Success          bool
	ScheduleID       string
	RegistrationID   string
	RegistrationUUID string
	// OldStatus is the status before the operation; NON-EXISTING on a freshly started schedule.
	OldStatus ScheduleStatus
	// NewStatus is the status after the operation, which is what to act on.
	NewStatus ScheduleStatus
	// ScheduledAt is a DateTimeZone, i.e. 2026-04-14T09:00:00+00:00: when the next charge is due. Absent on pause
	// and cancel, where there is no next charge.
	ScheduledAt      string
	MerchantMetaData string
	ErrorMessage     string
	ErrorCode        *int
}

// Registration is the registration this schedule bills, under whichever of the two spellings arrived, and
// whether either did. registrationUuid wins when both did.
func (r ScheduleResponse) Registration() (string, bool) {
	switch {
	case r.RegistrationUUID != "":
		return r.RegistrationUUID, true
	case r.RegistrationID != "":
		return r.RegistrationID, true
	}
	return "", false
}

// IsError reports whether the operation did not succeed.
func (r ScheduleResponse) IsError() bool { return !r.Success }

// OptionsResponse is an adapter's published list, from POST /options/{apiKey}/{optionsName}.
//
// The failure field is read under two names because the schema and the example disagree: the schema declares
// error (a string), while the endpoint's own error example sends errorMessage. [OptionsResponse.Failure]
// answers with whichever arrived. The wire shape of the list itself varies (an array of key/value objects, or
// an object of key to value); both read into Options in document order.
type OptionsResponse struct {
	Success      bool
	Options      []Option
	Error        string
	ErrorMessage string
}

// Failure is the reason the gateway gave for refusing, under whichever of the two spellings it used, and
// whether it gave one. errorMessage wins when both arrived.
func (r OptionsResponse) Failure() (string, bool) {
	switch {
	case r.ErrorMessage != "":
		return r.ErrorMessage, true
	case r.Error != "":
		return r.Error, true
	}
	return "", false
}

// Option is one entry of an options list: a value to send back to the gateway, and a label to show a customer.
type Option struct {
	Key   string
	Value string
}

// RedirectResult is a started hosted checkout: where to send the customer, and the two identifiers to persist
// before you do.
//
// Storing UUID against your order BEFORE the redirect is what makes the subsequent notification matchable. It is
// also the handle for a capture, refund or recurring charge later on.
type RedirectResult struct {
	RedirectURL   string
	RedirectType  RedirectType
	UUID          string
	PurchaseID    string
	PaymentMethod string
}

// NewRedirectResult takes the redirect out of response. It refuses a response with no redirectUrl, which is not
// a redirect, with an error matching [payments.ErrInvalidArgument].
func NewRedirectResult(response TransactionResponse) (RedirectResult, error) {
	if strings.TrimSpace(response.RedirectURL) == "" {
		return RedirectResult{}, payments.InvalidArgument("redirectUrl", "redirectUrl must not be empty")
	}
	return RedirectResult{
		RedirectURL:   response.RedirectURL,
		RedirectType:  response.RedirectType,
		UUID:          response.UUID,
		PurchaseID:    response.PurchaseID,
		PaymentMethod: response.PaymentMethod,
	}, nil
}

// IsIframe is true when the payment page is meant to be embedded rather than navigated to.
func (r RedirectResult) IsIframe() bool { return r.RedirectType == RedirectIframe }

// ScheduleData is the schedule a transaction belongs to, echoed on a transaction response and on a notification.
//
// Its presence is the ONLY way to tell that a callback describes a recurring charge rather than a one-off:
// transactionType has no SCHEDULE value, so a schedule's own charge arrives as an ordinary DEBIT.
type ScheduleData struct {
	ScheduleID     string
	ScheduleStatus ScheduleStatus
	// ScheduledAt is a DateTimeZone, i.e. 2026-04-14T09:00:00+00:00: when the next charge is due.
	ScheduledAt      string
	MerchantMetaData string
}

// PayByLinkData is what came back about an issued pay-by-link.
//
// The two published sources describe two different objects under this one name, and this is the prose
// documentation's version. The OpenAPI schema declares payByLinkData as two booleans, payByLink and sendViaEmail,
// an echo of the request that tells a caller nothing it did not already know. The prose documentation's own
// field table and JSON example instead publish expiresAt and cancelUrl, which are facts only the gateway holds.
// The schema is taken to be stale; both fields are read leniently, so a connector sending the schema's shape
// simply leaves these empty rather than failing to parse.
type PayByLinkData struct {
	// ExpiresAt is when the link stops being payable, e.g. "2023-08-21 14:13:02 UTC". Note the space-separated,
	// UTC-suffixed spelling, which is not the DateTimeZone format the rest of the API uses.
	ExpiresAt string
	// CancelURL is the endpoint that revokes the link. Its route, /api/v3/payByLink/{id}/cancel, appears in no
	// path definition in either source, only inside example values of this field, so its verb and body are
	// unknown and nothing here calls it.
	CancelURL string
}

// StatusError is one entry of a status response's errors array.
//
// It is deliberately not [TransactionError]: the status API names the same two concepts message and code, and its
// example shows code as a JSON string where the transaction API sends errorCode as a number. Modelling them as one
// type would mean papering over a difference the wire actually has.
type StatusError struct {
	Message        string
	Code           string
	AdapterMessage string
	AdapterCode    string
}

// TransactionError is one entry of a transaction response's errors array.
//
// ErrorCode is the gateway's consolidated code and is what application logic should branch on (0 when the entry
// carried none); AdapterCode and AdapterMessage come verbatim from the bank or PSP and exist for diagnosis, of
// which there are thousands of possible values.
type TransactionError struct {
	ErrorMessage   string
	ErrorCode      int
	AdapterMessage string
	AdapterCode    string
}

// cardOf is the card variant of data, if that is what it is.
func cardOf(data ReturnData) (CardData, bool) {
	card, ok := data.(CardData)
	return card, ok
}

// extraText is the value under key of a pass-through object as text, the way Java's Object::toString renders a
// scalar: text as it is, a number in plain form, a boolean as true or false. An absent key and a JSON null are
// both absent. A nested object or array has no Java-shaped text, so it is rendered as JSON.
func extraText(extra *jsonx.Object, key string) (string, bool) {
	value, _ := extra.Get(key)
	switch v := value.(type) {
	case nil:
		return "", false
	case string:
		return v, true
	case payments.Decimal:
		return v.String(), true
	case bool:
		if v {
			return "true", true
		}
		return "false", true
	}
	text, err := jsonx.WriteValue(value)
	if err != nil {
		return "", false
	}
	return text, true
}
