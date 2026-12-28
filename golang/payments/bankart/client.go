package bankart

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

const (
	contentType = "application/json; charset=utf-8"

	// emptyBody is what pause and cancel send. They declare a request body whose schema permits no properties at
	// all (maxProperties: 0) and mark it required, so an empty object is the only body that satisfies both; sending
	// no body would fail the "required" half.
	emptyBody = "{}"

	// maxResponseBytes bounds what is read from the gateway. Its documents are kilobytes; a megabyte is far beyond
	// anything it sends and keeps a hostile or broken endpoint from exhausting memory.
	maxResponseBytes = 1 << 20
)

// Client is a client for one Bankart gateway connector.
//
// Safe for concurrent use and intended to be built once and shared; it holds an [http.Client], which is expensive
// to create and safe to reuse. Every method takes a context for cancellation, and every request is also bounded by
// [Config.Timeout].
//
// # What returns an error and what does not
//
// A declined card is an outcome, not a failure of the call: the operation methods return a [TransactionResponse]
// with ReturnType ERROR and let the caller decide. What returns an error is everything the caller got wrong or
// cannot proceed past: a rejected signature or invalid request data ([*APIError]), an answer that states no
// verdict (an [*APIError] with OutcomeUnknown), a transport failure ([*TransportError]), or a convenience method
// whose promised shape did not arrive ([Client.StartCheckout]).
type Client struct {
	config Config
	http   *http.Client
	signer *signing.Signer
	clock  Clock
}

// NewClient builds a client with a default HTTP client (10 second connect timeout) and the wall clock.
func NewClient(config Config) (*Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return NewClientWith(config, &http.Client{Transport: transport}, SystemClock)
}

// NewClientWith builds a client around the given HTTP client and clock, which tests substitute.
func NewClientWith(config Config, httpClient *http.Client, clock Clock) (*Client, error) {
	if httpClient == nil {
		return nil, payments.InvalidArgument("httpClient", "httpClient must not be null")
	}
	if clock == nil {
		return nil, payments.InvalidArgument("clock", "clock must not be null")
	}
	c := &Client{config: config, http: httpClient, clock: clock}
	if config.SignsRequests() {
		signer, err := signing.NewSigner(config.SharedSecret)
		if err != nil {
			return nil, err
		}
		c.signer = signer
	}
	return c, nil
}

// Config is the configuration the client was built with.
func (c *Client) Config() Config { return c.config }

// ---------------------------------------------------------------- transactions

// Debit is a complete customer-to-merchant payment.
func (c *Client) Debit(ctx context.Context, request PaymentRequest) (TransactionResponse, error) {
	if request.CaptureInMinutes != "" {
		return TransactionResponse{}, payments.InvalidArgument("captureInMinutes", "captureInMinutes applies to preauthorize, not debit")
	}
	return c.transaction(ctx, "debit", request)
}

// Preauthorize reserves the amount on the customer's instrument, to be completed by [Client.Capture].
func (c *Client) Preauthorize(ctx context.Context, request PaymentRequest) (TransactionResponse, error) {
	return c.transaction(ctx, "preauthorize", request)
}

// Capture completes a preauthorization.
func (c *Client) Capture(ctx context.Context, request CaptureRequest) (TransactionResponse, error) {
	return c.transaction(ctx, "capture", request)
}

// Void cancels a preauthorization.
func (c *Client) Void(ctx context.Context, request VoidRequest) (TransactionResponse, error) {
	return c.transaction(ctx, "void", request)
}

// Refund pays back a captured or debited amount.
func (c *Client) Refund(ctx context.Context, request RefundRequest) (TransactionResponse, error) {
	return c.transaction(ctx, "refund", request)
}

// Register stores an instrument for later use without charging it.
func (c *Client) Register(ctx context.Context, request RegisterRequest) (TransactionResponse, error) {
	return c.transaction(ctx, "register", request)
}

// Deregister removes a stored instrument.
func (c *Client) Deregister(ctx context.Context, request DeregisterRequest) (TransactionResponse, error) {
	return c.transaction(ctx, "deregister", request)
}

// Payout sends money to a customer.
func (c *Client) Payout(ctx context.Context, request PayoutRequest) (TransactionResponse, error) {
	return c.transaction(ctx, "payout", request)
}

// IncrementalAuthorization raises or prolongs an authorization taken earlier by [Client.Preauthorize]. The
// request's amount is the increment, not the new total.
func (c *Client) IncrementalAuthorization(ctx context.Context, request IncrementalAuthorizationRequest) (TransactionResponse, error) {
	return c.transaction(ctx, "incrementalAuthorization", request)
}

// ---------------------------------------------------------------- schedules

// StartSchedule starts a schedule against an instrument registered by an earlier register, debit-with-register or
// preauthorize-with-register. The alternative is to start it inline, by attaching a [Schedule] to that transaction
// in the first place.
func (c *Client) StartSchedule(ctx context.Context, request StartScheduleRequest) (ScheduleResponse, error) {
	body, err := serialize(request)
	if err != nil {
		return ScheduleResponse{}, err
	}
	return c.schedule(ctx, "/schedule/"+c.config.APIKey+"/start", body)
}

// UpdateSchedule changes a running schedule in place: price, cadence or registration.
func (c *Client) UpdateSchedule(ctx context.Context, scheduleID string, request UpdateScheduleRequest) (ScheduleResponse, error) {
	body, err := serialize(request)
	if err != nil {
		return ScheduleResponse{}, err
	}
	return c.schedule(ctx, c.schedulePath(scheduleID, "update"), body)
}

// ShowSchedule is the schedule as the gateway sees it now, which is how a subscription is reconciled.
func (c *Client) ShowSchedule(ctx context.Context, scheduleID string) (ScheduleResponse, error) {
	r, err := c.send(ctx, http.MethodGet, c.schedulePath(scheduleID, "get"), "", scheduleVerdict)
	if err != nil {
		return ScheduleResponse{}, err
	}
	return convert(r, readScheduleResponse)
}

// PauseSchedule stops billing without ending the schedule; [Client.ContinueSchedule] resumes it.
func (c *Client) PauseSchedule(ctx context.Context, scheduleID string) (ScheduleResponse, error) {
	return c.schedule(ctx, c.schedulePath(scheduleID, "pause"), emptyBody)
}

// ContinueSchedule resumes a paused schedule on the date the request names.
func (c *Client) ContinueSchedule(ctx context.Context, scheduleID string, request ContinueScheduleRequest) (ScheduleResponse, error) {
	body, err := serialize(request)
	if err != nil {
		return ScheduleResponse{}, err
	}
	return c.schedule(ctx, c.schedulePath(scheduleID, "continue"), body)
}

// CancelSchedule ends a schedule. It takes effect at once and there is no deferred form: no field anywhere in the
// API asks for a cancellation at the end of the paid period.
func (c *Client) CancelSchedule(ctx context.Context, scheduleID string) (ScheduleResponse, error) {
	return c.schedule(ctx, c.schedulePath(scheduleID, "cancel"), emptyBody)
}

// ---------------------------------------------------------------- options

// Options is an adapter's published list, the banks behind an online-banking method typically.
//
// optionsName is a path segment rather than a body field: it names the adapter's list, and the request body carries
// only that adapter's own parameters.
//
// This is the one operation in the API that requires no authentication. Basic auth and the signature are sent
// anyway, since a gateway that ignores credentials it did not ask for costs nothing and one connector's
// configuration is not a reason to build a second request path.
func (c *Client) Options(ctx context.Context, optionsName string, request OptionsRequest) (OptionsResponse, error) {
	body, err := serialize(request)
	if err != nil {
		return OptionsResponse{}, err
	}
	r, err := c.send(ctx, http.MethodPost, "/options/"+c.config.APIKey+"/"+encodePathSegment(optionsName), body, optionsVerdict)
	if err != nil {
		return OptionsResponse{}, err
	}
	return convert(r, readOptionsResponse)
}

// ---------------------------------------------------------------- checkout

// StartCheckout starts a hosted-page checkout and insists on getting somewhere to send the customer.
//
// Persist the returned UUID against your order before redirecting. The notification that decides the payment
// arrives independently of the customer's browser, and may arrive first.
//
// It returns a [*TransactionFailedError] if the gateway declined the transaction outright, and an [*Error] if it
// answered with something other than a redirect, a connector configured for server-to-server use typically. After an
// [*Error] the buyer may have been charged: look the transaction up.
func (c *Client) StartCheckout(ctx context.Context, request PaymentRequest) (RedirectResult, error) {
	response, err := c.Debit(ctx, request)
	if err != nil {
		return RedirectResult{}, err
	}
	return toRedirect(response)
}

// StartRegistration is the same, for storing an instrument through the hosted page rather than charging it.
func (c *Client) StartRegistration(ctx context.Context, request RegisterRequest) (RedirectResult, error) {
	response, err := c.Register(ctx, request)
	if err != nil {
		return RedirectResult{}, err
	}
	return toRedirect(response)
}

func toRedirect(response TransactionResponse) (RedirectResult, error) {
	if response.ReturnType == ReturnError {
		return RedirectResult{}, NewTransactionFailedError(response)
	}
	if !response.Success || !response.IsRedirect() || strings.TrimSpace(response.RedirectURL) == "" {
		return RedirectResult{}, &Error{Message: fmt.Sprintf(
			"Expected a REDIRECT for a hosted checkout but the gateway answered %s (uuid %q, success %t)",
			response.ReturnType, response.UUID, response.Success)}
	}
	return NewRedirectResult(response)
}

// ---------------------------------------------------------------- status

// StatusByUUID is the recovery path after a timeout: a transaction may exist even though no response reached you,
// and this settles it without risking a second charge.
//
// Rate limited to 5 requests per minute per uuid, after which the gateway answers HTTP 429. This is a recovery
// path and not a polling loop: budget the five for the cases that matter, a timed-out call, a customer asking, an
// operator investigating.
func (c *Client) StatusByUUID(ctx context.Context, uuid string) (StatusResponse, error) {
	return c.status(ctx, "getByUuid", uuid)
}

// StatusByMerchantTransactionID is the same lookup, keyed on the identifier YOU chose, which is what makes it
// usable after a timeout, when no gateway UUID ever reached you.
//
// Rate limited to 5 requests per minute per merchantTransactionId, after which the gateway answers HTTP 429. The
// budget is per identifier, so retrying the same lookup in a tight loop exhausts it for that one transaction and
// nothing else.
func (c *Client) StatusByMerchantTransactionID(ctx context.Context, merchantTransactionID string) (StatusResponse, error) {
	return c.status(ctx, "getByMerchantTransactionId", merchantTransactionID)
}

// ---------------------------------------------------------------- plumbing

type validator interface{ Validate() error }

func (c *Client) transaction(ctx context.Context, operation string, request validator) (TransactionResponse, error) {
	body, err := serialize(request)
	if err != nil {
		return TransactionResponse{}, err
	}
	r, err := c.send(ctx, http.MethodPost, "/transaction/"+c.config.APIKey+"/"+operation, body, transactionVerdict)
	if err != nil {
		return TransactionResponse{}, err
	}
	if err := raiseIfGeneralError(r); err != nil {
		return TransactionResponse{}, err
	}
	return convert(r, readTransactionResponse)
}

func (c *Client) status(ctx context.Context, operation, identifier string) (StatusResponse, error) {
	r, err := c.send(ctx, http.MethodGet, "/status/"+c.config.APIKey+"/"+operation+"/"+encodePathSegment(identifier), "", statusVerdict)
	if err != nil {
		return StatusResponse{}, err
	}
	if err := raiseIfGeneralError(r); err != nil {
		return StatusResponse{}, err
	}
	return convert(r, readStatusResponse)
}

// schedule does NOT raise a failure as a general error, unlike a transaction. Its documented failure body is a
// ScheduleResponse carrying oldStatus and newStatus alongside the code: 7070, a schedule status that does not
// allow the operation, is only actionable if the caller can see what the status actually is, and
// raising would discard exactly that.
func (c *Client) schedule(ctx context.Context, path, body string) (ScheduleResponse, error) {
	r, err := c.send(ctx, http.MethodPost, path, body, scheduleVerdict)
	if err != nil {
		return ScheduleResponse{}, err
	}
	return convert(r, readScheduleResponse)
}

func (c *Client) schedulePath(scheduleID, operation string) string {
	return "/schedule/" + c.config.APIKey + "/" + encodePathSegment(scheduleID) + "/" + operation
}

// reply is a parsed body together with the status it arrived under. The status travels with the body because the
// general error shape is the same JSON whether it comes back as 200, 401 or 429, and a caller budgeting status
// lookups can only tell rate limiting from a rejected request by the status.
type reply struct {
	status int
	json   *jsonx.Object
	body   string
}

// The field that carries each kind of answer's verdict. Under a server error, an answer without it is not the
// gateway's: see [statesVerdict].
const (
	transactionVerdict = "returnType"
	scheduleVerdict    = "newStatus"
	statusVerdict      = "transactionStatus"
	optionsVerdict     = "success"
)

func (c *Client) send(ctx context.Context, method, path, body, verdict string) (reply, error) {
	target := c.config.BaseURL + path
	ctx, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()

	var payload io.Reader
	if method == http.MethodPost {
		payload = strings.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, payload)
	if err != nil {
		return reply{}, &Error{Message: "Could not build the request to " + target, Cause: err}
	}
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", c.basicAuth())
	if c.signer != nil {
		// The docs describe signing only for the transaction API's POSTs. A GET has no body, so the body component
		// is the hash of zero bytes; the Content-Type is sent (unusual on a GET) so that both sides have the same
		// string to sign.
		date := signing.FormatDate(c.clock.Now())
		signature := c.signer.Sign(method, []byte(body), contentType, date, signedURI(request.URL))
		// Both headers carry the same value. Date is what the docs require; X-Date is sent as well because the docs
		// give it precedence, so if anything between here and the gateway rewrites Date, the signed value still
		// arrives.
		request.Header.Set("Date", date)
		request.Header.Set("X-Date", date)
		request.Header.Set("X-Signature", signature)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return reply{}, &TransportError{Message: "Request to " + target + " failed", Cause: err}
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return reply{}, &TransportError{Message: "Request to " + target + " failed", Cause: err}
	}

	text := string(raw)
	unknown := mayHaveProcessed(response.StatusCode)
	if strings.TrimSpace(text) == "" {
		return reply{}, &APIError{Message: "Gateway returned a non-JSON body", HTTPStatus: response.StatusCode, RawBody: text, OutcomeUnknown: unknown}
	}
	parsed, err := jsonx.Parse(text)
	if err != nil {
		return reply{}, &APIError{
			Message:    "Gateway returned an unparseable body (HTTP " + strconv.Itoa(response.StatusCode) + ")",
			HTTPStatus: response.StatusCode, RawBody: text, OutcomeUnknown: unknown,
		}
	}
	object, ok := parsed.(*jsonx.Object)
	if !ok {
		return reply{}, &APIError{Message: "Gateway returned a non-JSON body", HTTPStatus: response.StatusCode, RawBody: text, OutcomeUnknown: unknown}
	}
	if !statesVerdict(response.StatusCode, object, verdict) {
		message := "Gateway answered HTTP " + strconv.Itoa(response.StatusCode) + " without a verdict"
		return reply{}, &APIError{
			Message:    errorMessage(object, message),
			ErrorCode:  lenientInt(getValue(object, "errorCode")),
			HTTPStatus: response.StatusCode, RawBody: text, OutcomeUnknown: unknown,
		}
	}
	return reply{status: response.StatusCode, json: object, body: text}, nil
}

func isServerError(status int) bool { return status >= 500 }

// mayHaveProcessed reports whether an answer without a verdict leaves the outcome open. Only a 4xx says by itself that
// the request was refused.
func mayHaveProcessed(status int) bool { return status < 400 || isServerError(status) }

// statesVerdict tells the gateway's own answer from one written by whatever stands in front of it. The status cannot
// decide: the gateway refuses a bad signature with HTTP 500 and errorCode 1004.
func statesVerdict(status int, o *jsonx.Object, verdict string) bool {
	if namesResult(o, verdict) {
		return true
	}
	code := lenientInt(getValue(o, "errorCode"))
	if isServerError(status) {
		return isRefusal(code) && !claimsSuccess(o)
	}
	return code != 0 || claimsSuccess(o)
}

func namesResult(o *jsonx.Object, field string) bool {
	switch value := getValue(o, field).(type) {
	case bool:
		return field == optionsVerdict
	case string:
		return strings.TrimSpace(value) != ""
	}
	return false
}

// duplicateTransaction refuses a transaction ID the gateway already has: the first of the two may have gone through.
const duplicateTransaction = 3004

// isRefusal holds the general error codes known to mean that nothing was processed.
func isRefusal(errorCode int) bool {
	switch errorCode {
	case 1002, 1004, 1009, 7040, 7070, 8001:
		return true
	}
	return false
}

// signedURI is the path the gateway signs, with the API key substituted, and the query string if any.
func signedURI(u *url.URL) string {
	if u.RawQuery == "" {
		return u.EscapedPath()
	}
	return u.EscapedPath() + "?" + u.RawQuery
}

// raiseIfGeneralError distinguishes the general error shape, {"success": false, "errorMessage": ..., "errorCode":
// ...}, from a failed transaction by its having no returnType. Authentication and signature rejections arrive this
// way, and no amount of retrying will change them.
//
// It reads leniently on purpose: this decides whether to raise at all, so a malformed field here must not turn a
// gateway refusal into a parse failure that hides the refusal's own code.
func raiseIfGeneralError(r reply) error {
	errorCode := getValue(r.json, "errorCode")
	if namesResult(r.json, transactionVerdict) || errorCode == nil {
		return nil
	}
	if claimsSuccess(r.json) {
		return nil
	}
	code := lenientInt(errorCode)
	return &APIError{
		Message:   errorMessage(r.json, "Gateway rejected the request"),
		ErrorCode: code, HTTPStatus: r.status, RawBody: r.body,
		OutcomeUnknown: code == duplicateTransaction,
	}
}

func errorMessage(o *jsonx.Object, fallback string) string {
	if text, ok := getValue(o, "errorMessage").(string); ok {
		return text
	}
	return fallback
}

func claimsSuccess(o *jsonx.Object) bool {
	return strings.EqualFold(lenientText(getValue(o, "success")), "true")
}

func getValue(o *jsonx.Object, key string) any {
	v, _ := o.Get(key)
	return v
}

// lenientText renders a scalar the way Java's String.valueOf does; anything else is "".
func lenientText(v any) string {
	switch value := v.(type) {
	case nil:
		return "null"
	case string:
		return value
	case bool:
		return strconv.FormatBool(value)
	case payments.Decimal:
		return value.String()
	}
	return ""
}

// lenientInt is the integer part, or 0 for anything that is not a 32-bit number.
func lenientInt(v any) int {
	d, err := payments.ParseDecimal(strings.TrimSpace(lenientText(v)))
	if err != nil {
		return 0
	}
	whole, _, _ := strings.Cut(d.String(), ".")
	n, err := strconv.ParseInt(whole, 10, 32)
	if err != nil {
		return 0
	}
	return int(n)
}

func convert[T any](r reply, read func(*jsonx.Object) (T, error)) (T, error) {
	value, err := read(r.json)
	if err != nil {
		var zero T
		return zero, &APIError{
			Message: "Could not read the gateway's response", HTTPStatus: r.status, RawBody: r.body,
			OutcomeUnknown: mayHaveProcessed(r.status),
		}
	}
	return value, nil
}

// serialize validates a request and renders its compact JSON body, exactly as it is signed and transmitted.
func serialize(request validator) (string, error) {
	if err := request.Validate(); err != nil {
		return "", err
	}
	body, err := writeRequest(request)
	if err != nil {
		var invalid *payments.InvalidArgumentError
		if errors.As(err, &invalid) {
			return "", err
		}
		return "", &Error{Message: "Could not serialise the request", Cause: err}
	}
	return body, nil
}

// encodePathSegment is URLEncoder.encode with + as %20: everything but letters, digits and . - * _ is escaped.
func encodePathSegment(value string) string {
	const hexDigits = "0123456789ABCDEF"
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		b := value[i]
		switch {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == '.', b == '-', b == '*', b == '_':
			out.WriteByte(b)
		default:
			out.WriteByte('%')
			out.WriteByte(hexDigits[b>>4])
			out.WriteByte(hexDigits[b&15])
		}
	}
	return out.String()
}

func (c *Client) basicAuth() string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(c.config.Username+":"+c.config.Password))
}
