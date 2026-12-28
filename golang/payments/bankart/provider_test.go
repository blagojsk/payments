package bankart_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/internal/fixtures"
	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

const (
	pvAPIKey      = "test-api-key"
	pvUsername    = "anyApiUser"
	pvPassword    = "myPassword"
	pvSecret      = "test-shared-secret"
	pvContentType = "application/json; charset=utf-8"
	pvCallbackURI = "/payments/bankart/callback"
	pvScheduleID  = "SC-7d2f-41a0-9c6e-b815-03fa-5e27"
	pvRedirect    = `{
  "success": true,
  "uuid": "7f3c91e2a4d05b8e6c15",
  "purchaseId": "20260321-7f3c91e2a4d05b8e6c15",
  "returnType": "REDIRECT",
  "redirectType": "fullpage",
  "redirectUrl": "https://gateway.example/pay/7f3c91e2a4",
  "paymentMethod": "Creditcard"
}`
)

var pvNow = time.Date(2026, 7, 14, 13, 15, 3, 0, time.UTC)

// ---------------------------------------------------------------- the stubbed gateway

// pvRequest is one request the stubbed gateway received.
type pvRequest struct {
	Method string
	URI    string
	Header http.Header
	Body   string
}

type pvReply struct {
	status int
	body   string
	reset  bool
}

// pvGateway answers scripted replies and records everything it is sent, the httptest form of the WireMock stub
// the Java suite used.
type pvGateway struct {
	server   *httptest.Server
	mu       sync.Mutex
	replies  map[string]pvReply
	requests []pvRequest
}

func pvNewGateway(t *testing.T) *pvGateway {
	t.Helper()
	g := &pvGateway{replies: map[string]pvReply{}}
	g.server = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.server.Close)
	return g
}

func (g *pvGateway) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	uri := r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		uri += "?" + r.URL.RawQuery
	}
	g.mu.Lock()
	g.requests = append(g.requests, pvRequest{Method: r.Method, URI: uri, Header: r.Header.Clone(), Body: string(body)})
	reply, scripted := g.replies[r.Method+" "+r.URL.EscapedPath()]
	g.mu.Unlock()

	switch {
	case !scripted:
		http.Error(w, "nothing scripted for "+r.Method+" "+uri, http.StatusNotFound)
	case reply.reset:
		// Drop the connection mid-exchange, which the client sees as a transport failure.
		if hijacker, ok := w.(http.Hijacker); ok {
			if conn, _, err := hijacker.Hijack(); err == nil {
				_ = conn.Close()
			}
		}
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(reply.status)
		_, _ = io.WriteString(w, reply.body)
	}
}

func (g *pvGateway) stub(method, path string, status int, body string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.replies[method+" "+path] = pvReply{status: status, body: body}
}

func (g *pvGateway) stubReset(method, path string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.replies[method+" "+path] = pvReply{reset: true}
}

func (g *pvGateway) received() []pvRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]pvRequest(nil), g.requests...)
}

func (g *pvGateway) reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = nil
}

func (g *pvGateway) only(t *testing.T) pvRequest {
	t.Helper()
	requests := g.received()
	if len(requests) != 1 {
		t.Fatalf("gateway received %d requests, want exactly 1: %+v", len(requests), requests)
	}
	return requests[0]
}

func (g *pvGateway) expectNothing(t *testing.T) {
	t.Helper()
	if requests := g.received(); len(requests) != 0 {
		t.Errorf("nothing may reach the gateway on a refusal, but it received %+v", requests)
	}
}

func pvTransactionPath(operation string) string {
	return "/api/v3/transaction/" + pvAPIKey + "/" + operation
}

func pvSchedulePath(scheduleID, operation string) string {
	return "/api/v3/schedule/" + pvAPIKey + "/" + scheduleID + "/" + operation
}

func (g *pvGateway) stubTransaction(operation, body string) {
	g.stub(http.MethodPost, pvTransactionPath(operation), http.StatusOK, body)
}

func (g *pvGateway) stubScheduleGet(body string) {
	g.stub(http.MethodGet, pvSchedulePath(pvScheduleID, "get"), http.StatusOK, body)
}

func (g *pvGateway) stubScheduleCancel(body string) {
	g.stub(http.MethodPost, pvSchedulePath(pvScheduleID, "cancel"), http.StatusOK, body)
}

// pvAssertSignature recomputes the signature from what was actually transmitted: the assertion that catches a
// body serialised one way and hashed another.
func pvAssertSignature(t *testing.T, request pvRequest, method, path string) {
	t.Helper()
	date := request.Header.Get("X-Date")
	if date != signing.FormatDate(pvNow) {
		t.Errorf("X-Date = %q, want the clock's %q", date, signing.FormatDate(pvNow))
	}
	if got := request.Header.Get("Date"); got != date {
		t.Errorf("Date = %q, want the value that was signed, %q", got, date)
	}
	signer, err := signing.NewSigner(pvSecret)
	if err != nil {
		t.Fatal(err)
	}
	if want := signer.Sign(method, []byte(request.Body), pvContentType, date, path); request.Header.Get("X-Signature") != want {
		t.Errorf("X-Signature = %q, want %q", request.Header.Get("X-Signature"), want)
	}
	if got := request.Header.Get("Content-Type"); got != pvContentType {
		t.Errorf("Content-Type = %q, want %q", got, pvContentType)
	}
}

func pvAssertBasicAuth(t *testing.T, request pvRequest) {
	t.Helper()
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(pvUsername+":"+pvPassword))
	if got := request.Header.Get("Authorization"); got != want {
		t.Errorf("Authorization = %q, want %q", got, want)
	}
}

// ---------------------------------------------------------------- building the provider

func pvConfig(t *testing.T, g *pvGateway) bankart.Config {
	t.Helper()
	config, err := bankart.NewConfig(g.server.URL+"/api/v3", pvAPIKey, pvUsername, pvPassword, pvSecret, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func pvClockFixed() bankart.Clock { return bankart.FixedClock(pvNow) }

func pvClientFor(t *testing.T, config bankart.Config, g *pvGateway) *bankart.Client {
	t.Helper()
	client, err := bankart.NewClientWith(config, g.server.Client(), pvClockFixed())
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func pvVerifier(t *testing.T) *bankart.NotificationVerifier {
	t.Helper()
	verifier, err := bankart.NewNotificationVerifierWith(pvSecret, signing.SHA512, 60*time.Second, pvClockFixed())
	if err != nil {
		t.Fatal(err)
	}
	return verifier
}

func pvProvider(t *testing.T, g *pvGateway) *bankart.PaymentProvider {
	t.Helper()
	provider, err := bankart.NewPaymentProviderWithClock(pvClientFor(t, pvConfig(t, g), g), pvVerifier(t), pvClockFixed())
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

// ---------------------------------------------------------------- assertion helpers

func pvAs[T error](t *testing.T, err error) T {
	t.Helper()
	var target T
	if err == nil {
		t.Fatalf("got no error, want %T", target)
	}
	if !errors.As(err, &target) {
		t.Fatalf("error %v is a %T, want %T", err, err, target)
	}
	return target
}

// pvPaymentFailure is pvAs for an error that must also be a member of the SPI's family.
func pvPaymentFailure[T error](t *testing.T, err error) T {
	t.Helper()
	target := pvAs[T](t, err)
	if !errors.Is(err, payments.ErrPayment) {
		t.Errorf("%T does not match payments.ErrPayment", err)
	}
	return target
}

func pvEvent[T payments.Event](t *testing.T, event payments.Event) T {
	t.Helper()
	got, ok := event.(T)
	if !ok {
		var want T
		t.Fatalf("event is a %T, want %T", event, want)
	}
	return got
}

func pvMoney(t *testing.T, amount, currency string) payments.Money {
	t.Helper()
	money, err := payments.MoneyOf(amount, currency)
	if err != nil {
		t.Fatal(err)
	}
	return money
}

func pvAssertMoney(t *testing.T, label string, got *payments.Money, amount, currency string) {
	t.Helper()
	want := pvMoney(t, amount, currency)
	if got == nil {
		t.Errorf("%s = nil, want %s", label, want)
		return
	}
	if !got.Equal(want) {
		t.Errorf("%s = %s, want %s", label, *got, want)
	}
}

func pvAssertEqual[T comparable](t *testing.T, label string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", label, got, want)
	}
}

func pvAssertTime(t *testing.T, label string, got time.Time, want string) {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, want)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(parsed) {
		t.Errorf("%s = %s, want %s", label, got.Format(time.RFC3339), want)
	}
}

func pvAssertContains(t *testing.T, label, got, fragment string) {
	t.Helper()
	if !strings.Contains(got, fragment) {
		t.Errorf("%s = %q, want it to contain %q", label, got, fragment)
	}
}

func pvJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var parsed map[string]any
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("body is not a JSON object: %v: %s", err, body)
	}
	return parsed
}

func pvObject(t *testing.T, parent map[string]any, key string) map[string]any {
	t.Helper()
	child, ok := parent[key].(map[string]any)
	if !ok {
		t.Fatalf("%q is not an object in %v", key, parent)
	}
	return child
}

func pvIntent(t *testing.T, builder *payments.IntentBuilder) payments.PaymentIntent {
	t.Helper()
	intent, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	return intent
}

func pvPlain(t *testing.T, reference, amount string) payments.PaymentIntent {
	t.Helper()
	return pvIntent(t, payments.NewIntentBuilder(reference).Amount(pvMoney(t, amount, "EUR")))
}

// ---------------------------------------------------------------- webhook helpers

func pvHeaders(body, date string) map[string]string {
	return pvHeadersSignedWith(pvSecret, "POST", body, pvContentType, date, pvCallbackURI, date)
}

// pvHeadersSignedWith signs with the given secret, method, content type and signed date, and delivers dateHeader
// as the Date and X-Date, so a test can make the two disagree.
func pvHeadersSignedWith(secret, method, body, contentType, signedDate, uri, dateHeader string) map[string]string {
	signer, err := signing.NewSigner(secret)
	if err != nil {
		panic(err)
	}
	return map[string]string{
		"Content-Type": contentType,
		"Date":         dateHeader,
		"X-Date":       dateHeader,
		"X-Signature":  signer.Sign(method, []byte(body), contentType, signedDate, uri),
	}
}

func pvWebhook(t *testing.T, body string, headers map[string]string) payments.InboundWebhook {
	t.Helper()
	webhook, err := payments.PostWebhook([]byte(body), pvCallbackURI, headers)
	if err != nil {
		t.Fatal(err)
	}
	return webhook
}

func pvHandleWith(t *testing.T, provider *bankart.PaymentProvider, body string, headers map[string]string) payments.Event {
	t.Helper()
	event, err := provider.HandleWebhook(pvWebhook(t, body, headers))
	if err != nil {
		t.Fatalf("HandleWebhook: %v", err)
	}
	return event
}

func pvHandleBody(t *testing.T, provider *bankart.PaymentProvider, body string) payments.Event {
	t.Helper()
	return pvHandleWith(t, provider, body, pvHeaders(body, signing.FormatDate(pvNow)))
}

func pvHandleFixture(t *testing.T, provider *bankart.PaymentProvider, fixture string) payments.Event {
	t.Helper()
	return pvHandleBody(t, provider, fixtures.Bankart(fixture))
}

func pvRefusal(t *testing.T, provider *bankart.PaymentProvider, body string, headers map[string]string) *payments.WebhookVerificationError {
	t.Helper()
	event, err := provider.HandleWebhook(pvWebhook(t, body, headers))
	if event != nil {
		t.Errorf("a refused webhook produced the event %#v", event)
	}
	refusal := pvPaymentFailure[*payments.WebhookVerificationError](t, err)
	pvAssertEqual(t, "refusal provider", refusal.Provider, "bankart")
	return refusal
}

// ================================================================ identity

func TestPVIdentityAndCapabilities(t *testing.T) {
	t.Run("the provider is bankart and declares exactly the eight capabilities it can serve", func(t *testing.T) {
		provider := pvProvider(t, pvNewGateway(t))

		pvAssertEqual(t, "id", provider.ID(), "bankart")
		pvAssertEqual(t, "ID constant", bankart.ID, "bankart")
		want := []payments.Capability{
			payments.CapabilityHostedCheckout,
			payments.CapabilityRecurringCheckout,
			payments.CapabilityWebhookSignature,
			payments.CapabilityRefund,
			payments.CapabilitySubscriptions,
			payments.CapabilityPlanChange,
			payments.CapabilityReconcile,
			payments.CapabilityTokenization,
		}
		got := provider.Capabilities()
		if len(got) != len(want) {
			t.Fatalf("capabilities = %v, want %v", got, want)
		}
		for i := range want {
			pvAssertEqual(t, "capability", got[i], want[i])
		}
		for _, capability := range want {
			if !payments.Supports(provider, capability) {
				t.Errorf("Supports(%s) = false", capability)
			}
		}
		// No field anywhere in the API defers a cancellation, and no non-browser payment rail exists.
		if payments.Supports(provider, payments.CapabilityCancelAtPeriodEnd) {
			t.Error("CANCEL_AT_PERIOD_END must not be declared")
		}
		if payments.Supports(provider, payments.CapabilityMachinePaymentURL) {
			t.Error("MACHINE_PAYMENT_URL must not be declared")
		}
	})

	t.Run("capabilities hands out a copy that a caller cannot use to change the declaration", func(t *testing.T) {
		provider := pvProvider(t, pvNewGateway(t))

		first := provider.Capabilities()
		first[0] = payments.CapabilityMachinePaymentURL
		_ = append(first[:1], payments.CapabilityCancelAtPeriodEnd)

		second := provider.Capabilities()
		pvAssertEqual(t, "number of capabilities", len(second), 8)
		pvAssertEqual(t, "first capability", second[0], payments.CapabilityHostedCheckout)
		if payments.Supports(provider, payments.CapabilityMachinePaymentURL) || payments.Supports(provider, payments.CapabilityCancelAtPeriodEnd) {
			t.Error("a caller's edit of the returned slice reached the declaration")
		}
	})

	t.Run("the constructors refuse a missing client, verifier or clock", func(t *testing.T) {
		g := pvNewGateway(t)
		client := pvClientFor(t, pvConfig(t, g), g)
		verifier := pvVerifier(t)

		cases := []struct {
			name     string
			build    func() (*bankart.PaymentProvider, error)
			mentions string
		}{
			{"neither", func() (*bankart.PaymentProvider, error) { return bankart.NewPaymentProvider(nil, nil) }, "client"},
			{"no client", func() (*bankart.PaymentProvider, error) { return bankart.NewPaymentProvider(nil, verifier) }, "client"},
			{"no verifier", func() (*bankart.PaymentProvider, error) { return bankart.NewPaymentProvider(client, nil) }, "verifier"},
			{"no clock", func() (*bankart.PaymentProvider, error) {
				return bankart.NewPaymentProviderWithClock(client, verifier, nil)
			}, "clock"},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				provider, err := c.build()
				if provider != nil {
					t.Errorf("got a provider %v from invalid arguments", provider)
				}
				if !errors.Is(err, payments.ErrInvalidArgument) {
					t.Fatalf("err = %v, want payments.ErrInvalidArgument", err)
				}
				invalid := pvAs[*payments.InvalidArgumentError](t, err)
				pvAssertEqual(t, "field", invalid.Field, c.mentions)
			})
		}

		provider, err := bankart.NewPaymentProvider(client, verifier)
		if err != nil || provider == nil {
			t.Fatalf("NewPaymentProvider with a client and verifier = %v, %v", provider, err)
		}
	})
}

// ================================================================ checkout

func TestPVCheckout(t *testing.T) {
	t.Run("a one-off checkout sends a debit", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", pvRedirect)
		customer := payments.NewCustomerBuilder().Reference("u-1").Email("a@example.com").Name("Ана Петровска").
			CountryCode("MK").VATNumber("MK4030000000000").Build()
		intent := pvIntent(t, payments.NewIntentBuilder("order-1").
			Amount(pvMoney(t, "9.99", "EUR")).
			Description("Premium Plan").
			URLs("https://k/s", "https://k/c", "https://k/e", "https://k/cb").
			Customer(customer).
			Metadata(map[string]string{"listing": "42"}))

		target, err := pvProvider(t, g).StartCheckout(intent)
		if err != nil {
			t.Fatal(err)
		}

		request := g.only(t)
		pvAssertEqual(t, "method", request.Method, http.MethodPost)
		pvAssertEqual(t, "uri", request.URI, pvTransactionPath("debit"))
		pvAssertSignature(t, request, "POST", pvTransactionPath("debit"))
		pvAssertBasicAuth(t, request)
		// The exact bytes: the signature covers them, and the writer emits the wire fields in the order Java did.
		// The VAT number has no field in Bankart's customer and is dropped.
		wantBody := `{"merchantTransactionId":"order-1","amount":"9.99","currency":"EUR",` +
			`"extraData":{"listing":"42"},` +
			`"successUrl":"https://k/s","cancelUrl":"https://k/c","errorUrl":"https://k/e","callbackUrl":"https://k/cb",` +
			`"description":"Premium Plan",` +
			`"customer":{"identification":"u-1","firstName":"Ана","lastName":"Петровска","billingCountry":"MK","email":"a@example.com"}}`
		pvAssertEqual(t, "body", request.Body, wantBody)
		body := pvJSON(t, request.Body)
		if _, ok := body["schedule"]; ok {
			t.Error("a one-off debit must carry no schedule")
		}
		if _, ok := body["withRegister"]; ok {
			t.Error("a one-off debit must not register the instrument")
		}

		pvAssertEqual(t, "redirectUrl", target.RedirectURL, "https://gateway.example/pay/7f3c91e2a4")
		pvAssertEqual(t, "checkoutRef", target.CheckoutRef, "7f3c91e2a4d05b8e6c15")
		pvAssertEqual(t, "iframe", target.Iframe, false)
		if _, ok := target.MachinePayment(); ok {
			t.Error("Bankart has no machine payment URL")
		}
	})

	t.Run("a one-word customer name goes in firstName rather than being split at nothing", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", pvRedirect)
		provider := pvProvider(t, g)

		_, err := provider.StartCheckout(pvIntent(t, payments.NewIntentBuilder("order-1").
			Amount(pvMoney(t, "1.00", "EUR")).
			Customer(payments.CustomerWithEmail("a@example.com"))))
		if err != nil {
			t.Fatal(err)
		}
		noName := pvObject(t, pvJSON(t, g.only(t).Body), "customer")
		if _, ok := noName["firstName"]; ok {
			t.Error("a customer with no name must not send a firstName")
		}
		pvAssertEqual(t, "email", noName["email"], any("a@example.com"))

		g.reset()
		_, err = provider.StartCheckout(pvIntent(t, payments.NewIntentBuilder("order-2").
			Amount(pvMoney(t, "1.00", "EUR")).
			Customer(payments.NewCustomerBuilder().Name("Prince").Build())))
		if err != nil {
			t.Fatal(err)
		}
		oneWord := pvObject(t, pvJSON(t, g.only(t).Body), "customer")
		pvAssertEqual(t, "firstName", oneWord["firstName"], any("Prince"))
		if _, ok := oneWord["lastName"]; ok {
			t.Error("a one-word name must not send a lastName")
		}
	})

	t.Run("a name is split on its last space after trimming", func(t *testing.T) {
		cases := []struct{ name, first, last string }{
			{"Jean Claude Van Damme", "Jean Claude Van", "Damme"},
			{"  Ана Петровска  ", "Ана", "Петровска"},
		}
		for _, c := range cases {
			g := pvNewGateway(t)
			g.stubTransaction("debit", pvRedirect)

			_, err := pvProvider(t, g).StartCheckout(pvIntent(t, payments.NewIntentBuilder("order-1").
				Amount(pvMoney(t, "1.00", "EUR")).
				Customer(payments.NewCustomerBuilder().Name(c.name).Build())))
			if err != nil {
				t.Fatal(err)
			}
			customer := pvObject(t, pvJSON(t, g.only(t).Body), "customer")
			pvAssertEqual(t, "firstName of "+c.name, customer["firstName"], any(c.first))
			pvAssertEqual(t, "lastName of "+c.name, customer["lastName"], any(c.last))
		}
	})

	t.Run("an iframe redirect is reported as one", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", strings.Replace(pvRedirect, `"fullpage"`, `"iframe"`, 1))

		target, err := pvProvider(t, g).StartCheckout(pvPlain(t, "order-1", "1.00"))
		if err != nil {
			t.Fatal(err)
		}
		pvAssertEqual(t, "iframe", target.Iframe, true)
	})

	t.Run("a recurring checkout registers the instrument and attaches the schedule", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", pvRedirect)
		intent := pvIntent(t, payments.NewIntentBuilder("sub-1").
			Amount(pvMoney(t, "9.99", "EUR")).
			Recurrence(payments.Monthly().StartingAt(time.Date(2020, 8, 1, 0, 0, 0, 0, time.UTC))).
			CallbackURL("https://k/cb"))

		if _, err := pvProvider(t, g).StartCheckout(intent); err != nil {
			t.Fatal(err)
		}

		request := g.only(t)
		pvAssertSignature(t, request, "POST", pvTransactionPath("debit"))
		// withRegister is what stores the instrument, and INITIAL is what the scheme rules demand of the first
		// charge of a series.
		wantBody := `{"merchantTransactionId":"sub-1","amount":"9.99","currency":"EUR",` +
			`"callbackUrl":"https://k/cb","withRegister":true,"transactionIndicator":"INITIAL",` +
			`"schedule":{"amount":"9.99","currency":"EUR","periodLength":1,"periodUnit":"MONTH",` +
			`"startDateTime":"2020-08-01T00:00:00+00:00","callbackUrl":"https://k/cb"}}`
		pvAssertEqual(t, "body", request.Body, wantBody)
	})

	t.Run("a start date in another zone is sent as UTC with the offset spelled out", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", pvRedirect)
		skopje := time.FixedZone("CEST", 2*60*60)
		intent := pvIntent(t, payments.NewIntentBuilder("sub-1").
			Amount(pvMoney(t, "9.99", "EUR")).
			Recurrence(payments.Yearly().StartingAt(time.Date(2020, 8, 1, 1, 30, 0, 0, skopje))))

		if _, err := pvProvider(t, g).StartCheckout(intent); err != nil {
			t.Fatal(err)
		}
		schedule := pvObject(t, pvJSON(t, g.only(t).Body), "schedule")
		pvAssertEqual(t, "startDateTime", schedule["startDateTime"], any("2020-07-31T23:30:00+00:00"))
		pvAssertEqual(t, "periodUnit", schedule["periodUnit"], any("YEAR"))
	})

	t.Run("every recurrence unit has a wire spelling", func(t *testing.T) {
		units := []struct {
			unit payments.PeriodUnit
			wire string
		}{
			{payments.PeriodDay, "DAY"},
			{payments.PeriodWeek, "WEEK"},
			{payments.PeriodMonth, "MONTH"},
			{payments.PeriodYear, "YEAR"},
		}
		for _, u := range units {
			g := pvNewGateway(t)
			g.stubTransaction("debit", pvRedirect)
			recurrence, err := payments.Every(2, u.unit)
			if err != nil {
				t.Fatal(err)
			}

			_, err = pvProvider(t, g).StartCheckout(pvIntent(t, payments.NewIntentBuilder("sub-1").
				Amount(pvMoney(t, "1.00", "EUR")).Recurrence(recurrence)))
			if err != nil {
				t.Fatal(err)
			}

			schedule := pvObject(t, pvJSON(t, g.only(t).Body), "schedule")
			pvAssertEqual(t, "periodUnit", schedule["periodUnit"], any(u.wire))
			pvAssertEqual(t, "periodLength", schedule["periodLength"], any(float64(2)))
			if _, ok := schedule["startDateTime"]; ok {
				t.Error("a schedule with no start date must not send startDateTime")
			}
		}
	})

	t.Run("a recurring intent carrying only a planRef is refused by name", func(t *testing.T) {
		g := pvNewGateway(t)
		intent := pvIntent(t, payments.NewIntentBuilder("sub-1").PlanRef("premium-monthly"))

		target, err := pvProvider(t, g).StartCheckout(intent)

		pvAssertEqual(t, "redirect", target, payments.RedirectTarget{})
		refusal := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertContains(t, "message", refusal.Message, "no plan catalogue")
		pvAssertContains(t, "message", refusal.Message, "premium-monthly")
		pvAssertEqual(t, "provider", refusal.Provider, "bankart")
		pvAssertEqual(t, "outcomeUnknown", refusal.OutcomeUnknown, false)
		g.expectNothing(t)
	})

	t.Run("a recurrence with no amount is refused", func(t *testing.T) {
		g := pvNewGateway(t)
		intent := pvIntent(t, payments.NewIntentBuilder("sub-1").PlanRef("premium-monthly").Recurrence(payments.Monthly()))

		_, err := pvProvider(t, g).StartCheckout(intent)

		refusal := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertContains(t, "message", refusal.Message, "requires its own amount and currency")
		pvAssertContains(t, "message", refusal.Message, "premium-monthly")
		g.expectNothing(t)
	})

	t.Run("a trial is refused rather than approximated with a deferred first charge", func(t *testing.T) {
		g := pvNewGateway(t)
		intent := pvIntent(t, payments.NewIntentBuilder("sub-1").
			Amount(pvMoney(t, "9.99", "EUR")).
			Recurrence(payments.Monthly().WithTrialDays(14)))

		_, err := pvProvider(t, g).StartCheckout(intent)

		refusal := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertContains(t, "message", refusal.Message, "no trial")
		g.expectNothing(t)
	})

	t.Run("a plan reference alongside a recurrence and an amount is served from the amount", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", pvRedirect)
		intent := pvIntent(t, payments.NewIntentBuilder("sub-1").
			PlanRef("premium-monthly").
			Amount(pvMoney(t, "9.99", "EUR")).
			Recurrence(payments.Monthly()))

		if _, err := pvProvider(t, g).StartCheckout(intent); err != nil {
			t.Fatal(err)
		}
		body := pvJSON(t, g.only(t).Body)
		pvObject(t, body, "schedule")
		if strings.Contains(g.only(t).Body, "premium-monthly") {
			t.Error("the plan reference names nothing Bankart knows and must not be sent")
		}
	})

	t.Run("an intent that is not valid never reaches the gateway", func(t *testing.T) {
		g := pvNewGateway(t)
		provider := pvProvider(t, g)

		for name, intent := range map[string]payments.PaymentIntent{
			"the zero intent":   {},
			"no amount or plan": {MerchantReference: "order-1"},
			"a bad currency":    {MerchantReference: "order-1", Amount: &payments.Money{Amount: payments.MustDecimal("1.00"), Currency: "eur"}},
			"a bad recurrence": {
				MerchantReference: "order-1",
				Amount:            &payments.Money{Amount: payments.MustDecimal("1.00"), Currency: "EUR"},
				Recurrence:        &payments.Recurrence{PeriodLength: 0, Unit: payments.PeriodMonth},
			},
		} {
			_, err := provider.StartCheckout(intent)
			if !errors.Is(err, payments.ErrInvalidArgument) {
				t.Errorf("%s: err = %v, want payments.ErrInvalidArgument", name, err)
			}
		}
		g.expectNothing(t)
	})

	t.Run("an amount with more decimals than the gateway takes is refused before it is sent", func(t *testing.T) {
		g := pvNewGateway(t)
		intent := payments.PaymentIntent{
			MerchantReference: "order-1",
			Amount:            &payments.Money{Amount: payments.MustDecimal("1.0001"), Currency: "EUR"},
		}

		_, err := pvProvider(t, g).StartCheckout(intent)

		// A request the library refused to build passes through as the caller's own mistake, not as a gateway verdict.
		if !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("err = %v, want payments.ErrInvalidArgument", err)
		}
		if errors.Is(err, payments.ErrPayment) {
			t.Error("a malformed request is the caller's, not a member of the payment-failure family")
		}
		g.expectNothing(t)
	})
}

// ================================================================ errors at the boundary

func TestPVCheckoutErrors(t *testing.T) {
	t.Run("a decline becomes a declined error", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", `{
  "success": false,
  "uuid": "7f3c91e2a4d05b8e6c15",
  "returnType": "ERROR",
  "errors": [{"errorMessage": "Stolen card", "errorCode": 2016, "adapterMessage": "declined", "adapterCode": "05"}]
}`)

		_, err := pvProvider(t, g).StartCheckout(pvPlain(t, "order-1", "1.00"))

		declined := pvPaymentFailure[*payments.DeclinedError](t, err)
		pvAssertEqual(t, "provider", declined.Provider, "bankart")
		pvAssertEqual(t, "declineCode", declined.DeclineCode, "2016")
		pvAssertContains(t, "message", declined.Message, "Stolen card")
	})

	t.Run("a decline that names no error carries no decline code", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", `{"success":false,"uuid":"u-1","returnType":"ERROR"}`)

		_, err := pvProvider(t, g).StartCheckout(pvPlain(t, "order-1", "1.00"))

		declined := pvPaymentFailure[*payments.DeclinedError](t, err)
		pvAssertEqual(t, "declineCode", declined.DeclineCode, "")
	})

	t.Run("a rejected request becomes a provider error carrying the gateway's own code", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", `{"success":false,"errorMessage":"Invalid signature","errorCode":1004}`)

		_, err := pvProvider(t, g).StartCheckout(pvPlain(t, "order-1", "1.00"))

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertEqual(t, "code", failure.Code, "1004")
		pvAssertEqual(t, "message", failure.Message, "Invalid signature")
		pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, false)
		pvAssertEqual(t, "provider", failure.Provider, "bankart")
		if api := pvAs[*bankart.APIError](t, err); api.ErrorCode != 1004 {
			t.Errorf("the cause is an APIError with code %d, want 1004", api.ErrorCode)
		}
	})

	t.Run("a transport failure leaves the outcome unknown", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubReset(http.MethodPost, pvTransactionPath("debit"))

		_, err := pvProvider(t, g).StartCheckout(pvPlain(t, "order-1", "1.00"))

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		if !failure.OutcomeUnknown {
			t.Error("retrying a payment that may have gone through charges the buyer twice, so the outcome must be unknown")
		}
		pvAssertEqual(t, "code", failure.Code, "")
		pvAs[*bankart.TransportError](t, err)
	})

	t.Run("a 502 that is not JSON is a provider error whose outcome is unknown", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stub(http.MethodPost, pvTransactionPath("debit"), http.StatusBadGateway, "<html>Bad gateway</html>")

		_, err := pvProvider(t, g).StartCheckout(pvPlain(t, "order-1", "1.00"))

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, true)
		api := pvAs[*bankart.APIError](t, err)
		pvAssertEqual(t, "http status", api.HTTPStatus, http.StatusBadGateway)
	})

	t.Run("a connector that answers FINISHED instead of REDIRECT may have charged the buyer", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("debit", `{"success":true,"uuid":"u","returnType":"FINISHED"}`)

		target, err := pvProvider(t, g).StartCheckout(pvPlain(t, "order-1", "1.00"))

		pvAssertEqual(t, "redirect", target, payments.RedirectTarget{})
		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, true)
		pvAssertContains(t, "message", failure.Message, "REDIRECT")
		pvAssertContains(t, "message", failure.Message, `uuid "u"`)
		if !errors.Is(err, bankart.ErrBankart) {
			t.Error("the cause chain should still lead to bankart.ErrBankart for a caller who wants it")
		}
	})

	t.Run("a request the library could not build is a provider error with no code", func(t *testing.T) {
		g := pvNewGateway(t)
		config := pvConfig(t, g)
		config.BaseURL = "http://127.0.0.1:1/\x7f"

		provider, err := bankart.NewPaymentProviderWithClock(pvClientFor(t, config, g), pvVerifier(t), pvClockFixed())
		if err != nil {
			t.Fatal(err)
		}
		_, err = provider.StartCheckout(pvPlain(t, "order-1", "1.00"))

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertEqual(t, "code", failure.Code, "")
		pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, false)
		g.expectNothing(t)
	})
}

// ================================================================ webhook mapping

func TestPVWebhookMapping(t *testing.T) {
	provider := pvProvider(t, pvNewGateway(t))

	t.Run("a successful debit becomes PaymentSucceeded", func(t *testing.T) {
		event := pvEvent[payments.PaymentSucceeded](t, pvHandleFixture(t, provider, "notification-success.json"))

		pvAssertEqual(t, "paymentRef", event.PaymentRef, "7f3c91e2a4d05b8e6c15")
		pvAssertEqual(t, "merchantReference", event.MerchantReference, "2026-03-14-0007")
		pvAssertMoney(t, "amount", event.Amount, "9.99", "EUR")
		pvAssertEqual(t, "subscriptionRef", event.SubscriptionRef, "")
		pvAssertEqual(t, "eventId", event.Header.EventID, "7f3c91e2a4d05b8e6c15")
		pvAssertEqual(t, "acknowledgement", event.Header.Acknowledgement, "OK")
		pvAssertEqual(t, "provider", event.Header.Provider, "bankart")
		if !event.Header.OccurredAt.Equal(pvNow) {
			t.Errorf("occurredAt = %s, want the signed Date %s", event.Header.OccurredAt, pvNow)
		}
		pvAssertContains(t, "rawPayload", event.Header.RawPayload, "7f3c91e2a4d05b8e6c15")
		pvAssertEqual(t, "rawPayload", event.Header.RawPayload, fixtures.Bankart("notification-success.json"))
		// The accessors agree with the field the test read.
		pvAssertEqual(t, "payments.EventID", payments.EventID(event), "7f3c91e2a4d05b8e6c15")
		pvAssertEqual(t, "payments.Acknowledgement", payments.Acknowledgement(event), "OK")
	})

	t.Run("a capture moves money; a preauthorize or an incremental authorization does not", func(t *testing.T) {
		body := `{"result":"OK","uuid":"u-1","merchantTransactionId":"tx-1","transactionType":"CAPTURE","amount":"9.99","currency":"EUR"}`

		captured := pvEvent[payments.PaymentSucceeded](t, pvHandleBody(t, provider, body))
		pvAssertEqual(t, "paymentRef", captured.PaymentRef, "u-1")

		preauthorized := pvEvent[payments.UnknownEvent](t, pvHandleBody(t, provider, strings.Replace(body, "CAPTURE", "PREAUTHORIZE", 1)))
		pvAssertEqual(t, "providerEventType", preauthorized.ProviderEventType, "OK:PREAUTHORIZE")

		incremental := pvEvent[payments.UnknownEvent](t, pvHandleBody(t, provider, strings.Replace(body, "CAPTURE", "INCREMENTAL-AUTHORIZATION", 1)))
		pvAssertEqual(t, "providerEventType", incremental.ProviderEventType, "OK:INCREMENTAL_AUTHORIZATION")

		unreadable := pvEvent[payments.UnknownEvent](t, pvHandleBody(t, provider, `{"result":"OK","uuid":"u-2"}`))
		pvAssertEqual(t, "providerEventType", unreadable.ProviderEventType, "OK:UNKNOWN")
	})

	t.Run("a failed debit becomes PaymentFailed", func(t *testing.T) {
		event := pvEvent[payments.PaymentFailed](t, pvHandleFixture(t, provider, "notification-error.json"))

		pvAssertEqual(t, "paymentRef", event.PaymentRef, "7f3c91e2a4d05b8e6c15")
		pvAssertEqual(t, "merchantReference", event.MerchantReference, "2026-03-14-0008")
		pvAssertEqual(t, "subscriptionRef", event.SubscriptionRef, "")
		pvAssertEqual(t, "subscriptionStatus", event.SubscriptionStatus, payments.SubscriptionStatus(""))
		pvAssertEqual(t, "declineCode", event.DeclineCode, "2016")
		pvAssertEqual(t, "reason", event.Reason, "STOLEN_CARD")
		pvAssertMoney(t, "amount", event.Amount, "9.99", "EUR")
	})

	t.Run("a failure with no code and no amount still maps, and carries no decline code", func(t *testing.T) {
		event := pvEvent[payments.PaymentFailed](t, pvHandleBody(t, provider, `{"result":"ERROR","uuid":"e-1","transactionType":"DEBIT"}`))

		pvAssertEqual(t, "declineCode", event.DeclineCode, "")
		if event.Amount != nil {
			t.Errorf("amount = %v, want none", *event.Amount)
		}
	})

	t.Run("chargebacks and reversals map to their own events", func(t *testing.T) {
		opened := pvEvent[payments.ChargebackOpened](t, pvHandleFixture(t, provider, "notification-chargeback.json"))
		pvAssertEqual(t, "paymentRef", opened.PaymentRef, "OrigTx7Q2mK9")
		pvAssertEqual(t, "chargebackRef", opened.ChargebackRef, "7f3c91e2a4d05b8e6c15")
		pvAssertEqual(t, "reason", opened.Reason, "Cardholder dispute")
		pvAssertEqual(t, "merchantReference", opened.MerchantReference, "2026-03-14-0009")
		pvAssertMoney(t, "amount", opened.Amount, "9.99", "EUR")

		reversed := pvEvent[payments.ChargebackReversed](t, pvHandleFixture(t, provider, "notification-chargeback-reversal.json"))
		pvAssertEqual(t, "paymentRef", reversed.PaymentRef, "OrigTx7Q2mK9")
		pvAssertEqual(t, "chargebackRef", reversed.ChargebackRef, "Cbk5Wn8Rt3Lp0Z")
		pvAssertEqual(t, "reason", reversed.Reason, "Dispute resolved")
		pvAssertEqual(t, "merchantReference", reversed.MerchantReference, "2026-03-14-0011")
		pvAssertMoney(t, "amount", reversed.Amount, "9.99", "EUR")
	})

	t.Run("a chargeback with no chargebackData still produces the event, off the notification itself", func(t *testing.T) {
		body := `{"result":"OK","uuid":"cb-1","merchantTransactionId":"tx-1","transactionType":"CHARGEBACK","amount":"9.99","currency":"EUR","message":"Fraud"}`

		opened := pvEvent[payments.ChargebackOpened](t, pvHandleBody(t, provider, body))
		pvAssertEqual(t, "paymentRef", opened.PaymentRef, "cb-1")
		pvAssertEqual(t, "chargebackRef", opened.ChargebackRef, "cb-1")
		pvAssertMoney(t, "amount", opened.Amount, "9.99", "EUR")
		pvAssertEqual(t, "reason", opened.Reason, "Fraud")
		pvAssertEqual(t, "merchantReference", opened.MerchantReference, "tx-1")

		reversed := pvEvent[payments.ChargebackReversed](t, pvHandleBody(t, provider, strings.Replace(body, "CHARGEBACK", "CHARGEBACK-REVERSAL", 1)))
		pvAssertEqual(t, "paymentRef", reversed.PaymentRef, "cb-1")
		pvAssertEqual(t, "chargebackRef", reversed.ChargebackRef, "cb-1")
		pvAssertMoney(t, "amount", reversed.Amount, "9.99", "EUR")
		pvAssertEqual(t, "reason", reversed.Reason, "Fraud")
		pvAssertEqual(t, "merchantReference", reversed.MerchantReference, "tx-1")
	})

	t.Run("chargeback data that names no currency leaves the amount unstated rather than borrowing the notification's", func(t *testing.T) {
		data := `"originalUuid":"o-1","originalMerchantTransactionId":"m-1","amount":"1.00","reason":"R"`
		opened := pvEvent[payments.ChargebackOpened](t, pvHandleBody(t, provider,
			`{"result":"OK","uuid":"cb-1","transactionType":"CHARGEBACK","amount":"9.99","currency":"EUR","chargebackData":{`+data+`}}`))
		pvAssertEqual(t, "paymentRef", opened.PaymentRef, "o-1")
		pvAssertEqual(t, "merchantReference", opened.MerchantReference, "m-1")
		if opened.Amount != nil {
			t.Errorf("amount = %v, want none", *opened.Amount)
		}

		reversed := pvEvent[payments.ChargebackReversed](t, pvHandleBody(t, provider,
			`{"result":"OK","uuid":"cb-2","transactionType":"CHARGEBACK-REVERSAL","amount":"9.99","currency":"EUR","chargebackReversalData":{`+
				data+`,"chargebackUuid":"c-1"}}`))
		pvAssertEqual(t, "chargebackRef", reversed.ChargebackRef, "c-1")
		if reversed.Amount != nil {
			t.Errorf("amount = %v, want none", *reversed.Amount)
		}
	})

	t.Run("a refund notification becomes Refunded", func(t *testing.T) {
		body := `{"result":"OK","uuid":"rf-1","merchantTransactionId":"tx-refund","transactionType":"REFUND","amount":"4.99","currency":"EUR","message":"Goodwill"}`

		refunded := pvEvent[payments.Refunded](t, pvHandleBody(t, provider, body))
		pvAssertEqual(t, "refundRef", refunded.RefundRef, "rf-1")
		pvAssertEqual(t, "paymentRef", refunded.PaymentRef, "tx-refund")
		pvAssertEqual(t, "merchantReference", refunded.MerchantReference, "tx-refund")
		pvAssertMoney(t, "amount", refunded.Amount, "4.99", "EUR")
		pvAssertEqual(t, "reason", refunded.Reason, "Goodwill")

		bare := pvEvent[payments.Refunded](t, pvHandleBody(t, provider, `{"result":"OK","uuid":"rf-2","transactionType":"REFUND"}`))
		if bare.Amount != nil {
			t.Errorf("amount = %v, want none", *bare.Amount)
		}
	})

	t.Run("a completed hosted registration is the one checkout completion Bankart can signal", func(t *testing.T) {
		body := `{"result":"OK","uuid":"reg-1","merchantTransactionId":"order-9","transactionType":"REGISTER"}`

		completed := pvEvent[payments.CheckoutCompleted](t, pvHandleBody(t, provider, body))
		pvAssertEqual(t, "checkoutRef", completed.CheckoutRef, "reg-1")
		pvAssertEqual(t, "merchantReference", completed.MerchantReference, "order-9")
		pvAssertEqual(t, "paymentRef", completed.PaymentRef, "reg-1")
		if completed.Amount != nil {
			t.Errorf("amount = %v, want none", *completed.Amount)
		}

		withAmount := pvEvent[payments.CheckoutCompleted](t, pvHandleBody(t, provider,
			`{"result":"OK","uuid":"reg-2","transactionType":"REGISTER","amount":"1.00","currency":"EUR"}`))
		pvAssertMoney(t, "amount", withAmount.Amount, "1.00", "EUR")
	})

	t.Run("a schedule's own charge arrives as a plain DEBIT and is told apart only by scheduleData", func(t *testing.T) {
		renewed := pvEvent[payments.SubscriptionRenewed](t, pvHandleFixture(t, provider, "notification-schedule-debit.json"))

		pvAssertEqual(t, "subscriptionRef", renewed.SubscriptionRef, pvScheduleID)
		pvAssertEqual(t, "status", renewed.Status, payments.StatusActive)
		pvAssertTime(t, "currentPeriodEnd", renewed.CurrentPeriodEnd, "2026-05-14T09:00:00Z")
		pvAssertMoney(t, "amount", renewed.Amount, "9.99", "EUR")
		pvAssertEqual(t, "paymentRef", renewed.PaymentRef, "4a6e8c0b2d9f1e3a5c77")
	})

	t.Run("a scheduled renewal with no amount still maps", func(t *testing.T) {
		renewed := pvEvent[payments.SubscriptionRenewed](t, pvHandleBody(t, provider, `{"result":"OK","uuid":"u-1","transactionType":"DEBIT",`+
			`"scheduleData":{"scheduleId":"SC-1","scheduleStatus":"ACTIVE","scheduledAt":"2026-05-14T09:00:00+02:00"}}`))
		if renewed.Amount != nil {
			t.Errorf("amount = %v, want none", *renewed.Amount)
		}
		// The offset is honoured and the instant reported in UTC.
		pvAssertTime(t, "currentPeriodEnd", renewed.CurrentPeriodEnd, "2026-05-14T07:00:00Z")
		pvAssertEqual(t, "currentPeriodEnd zone", renewed.CurrentPeriodEnd.Location(), time.UTC)
	})

	t.Run("a scheduled register becomes SubscriptionCreated", func(t *testing.T) {
		created := pvEvent[payments.SubscriptionCreated](t, pvHandleFixture(t, provider, "notification-schedule-register.json"))

		pvAssertEqual(t, "subscriptionRef", created.SubscriptionRef, pvScheduleID)
		pvAssertEqual(t, "status", created.Status, payments.StatusActive)
		pvAssertTime(t, "currentPeriodEnd", created.CurrentPeriodEnd, "2026-04-14T09:00:00Z")
		pvAssertEqual(t, "merchantReference", created.MerchantReference, "2026-03-14-0020")
		if created.Amount != nil {
			t.Errorf("amount = %v, want none", *created.Amount)
		}

		withAmount := pvEvent[payments.SubscriptionCreated](t, pvHandleBody(t, provider, `{"result":"OK","uuid":"u-1","transactionType":"REGISTER",`+
			`"amount":"9.99","currency":"EUR","scheduleData":{"scheduleId":"SC-1","scheduleStatus":"ACTIVE"}}`))
		pvAssertMoney(t, "amount", withAmount.Amount, "9.99", "EUR")
		if !withAmount.CurrentPeriodEnd.IsZero() {
			t.Errorf("currentPeriodEnd = %s, want none", withAmount.CurrentPeriodEnd)
		}
	})

	t.Run("a cancelled schedule becomes SubscriptionCancelled", func(t *testing.T) {
		cancelled := pvEvent[payments.SubscriptionCancelled](t, pvHandleFixture(t, provider, "notification-schedule-cancelled.json"))

		pvAssertEqual(t, "subscriptionRef", cancelled.SubscriptionRef, pvScheduleID)
		pvAssertEqual(t, "status", cancelled.Status, payments.StatusCancelled)
		pvAssertEqual(t, "timing", cancelled.Timing, payments.TimingImmediate)
		if !cancelled.EffectiveAt.Equal(pvNow) {
			t.Errorf("effectiveAt = %s, want %s", cancelled.EffectiveAt, pvNow)
		}
		pvAssertEqual(t, "reason", cancelled.Reason, "Schedule stopped")
	})

	t.Run("a paused schedule has no event in this SPI and must not be reported as a cancellation", func(t *testing.T) {
		paused := pvEvent[payments.UnknownEvent](t, pvHandleFixture(t, provider, "notification-schedule-paused.json"))

		pvAssertEqual(t, "providerEventType", paused.ProviderEventType, "schedule-paused")
		pvAssertEqual(t, "rawPayload", paused.Header.RawPayload, fixtures.Bankart("notification-schedule-paused.json"))
	})

	t.Run("a failed scheduled charge carries the subscription and its status", func(t *testing.T) {
		failed := pvEvent[payments.PaymentFailed](t, pvHandleFixture(t, provider, "notification-schedule-failed.json"))

		pvAssertEqual(t, "subscriptionRef", failed.SubscriptionRef, pvScheduleID)
		pvAssertEqual(t, "subscriptionStatus", failed.SubscriptionStatus, payments.StatusPastDue)
		pvAssertEqual(t, "declineCode", failed.DeclineCode, "2016")
		pvAssertEqual(t, "reason", failed.Reason, "Declined at renewal")
		pvAssertEqual(t, "paymentRef", failed.PaymentRef, "4a6e8c0b2d9f1e3a5c80")
		pvAssertMoney(t, "amount", failed.Amount, "9.99", "EUR")
	})

	t.Run("a pending notification is kept as a verified fact rather than guessed at", func(t *testing.T) {
		pending := pvEvent[payments.UnknownEvent](t, pvHandleBody(t, provider, `{"result":"PENDING","uuid":"p-1","transactionType":"DEBIT"}`))
		pvAssertEqual(t, "providerEventType", pending.ProviderEventType, "PENDING:DEBIT")

		bare := pvEvent[payments.UnknownEvent](t, pvHandleBody(t, provider, `{"uuid":"p-2"}`))
		pvAssertEqual(t, "providerEventType", bare.ProviderEventType, "UNKNOWN:UNKNOWN")

		scheduled := pvEvent[payments.UnknownEvent](t, pvHandleBody(t, provider,
			`{"result":"PENDING","uuid":"p-3","transactionType":"DEBIT","scheduleData":{"scheduleId":"SC-1","scheduleStatus":"ACTIVE"}}`))
		pvAssertEqual(t, "providerEventType", scheduled.ProviderEventType, "PENDING:DEBIT")
	})

	t.Run("a callback with no uuid keeps an id stable across redeliveries, and stays uninterpreted", func(t *testing.T) {
		// Every typed event is built around the gateway's uuid. Without one there is no payment ref to carry, so
		// the verified fact is kept as an UnknownEvent rather than guessed into shape.
		typed := pvHandleBody(t, provider, `{"result":"OK","merchantTransactionId":"tx-7","transactionType":"DEBIT"}`)
		unknown := pvEvent[payments.UnknownEvent](t, typed)
		pvAssertEqual(t, "eventId", payments.EventID(typed), "DEBIT:tx-7")
		pvAssertEqual(t, "providerEventType", unknown.ProviderEventType, "OK:DEBIT")

		untyped := pvHandleBody(t, provider, `{"result":"OK","merchantTransactionId":"tx-7"}`)
		pvAssertEqual(t, "eventId", payments.EventID(untyped), "UNKNOWN:tx-7")

		blank := pvHandleBody(t, provider, `{"result":"OK","uuid":"  ","merchantTransactionId":"tx-8","transactionType":"CAPTURE"}`)
		pvEvent[payments.UnknownEvent](t, blank)
		pvAssertEqual(t, "eventId", payments.EventID(blank), "CAPTURE:tx-8")

		// The same callback delivered again is the same event, which is what dedupes it.
		again := pvHandleBody(t, provider, `{"result":"OK","merchantTransactionId":"tx-7","transactionType":"DEBIT"}`)
		pvAssertEqual(t, "eventId on redelivery", payments.EventID(again), "DEBIT:tx-7")
	})

	t.Run("a Date the gateway spells with UTC rather than GMT still dates the event", func(t *testing.T) {
		body := `{"result":"OK","uuid":"u-1","transactionType":"DEBIT"}`
		date := "Tue, 14 Jul 2026 13:15:03 UTC"

		event := pvHandleWith(t, provider, body, pvHeaders(body, date))

		if got := payments.EventOccurredAt(event); !got.Equal(pvNow) {
			t.Errorf("occurredAt = %s, want %s", got, pvNow)
		}
	})

	t.Run("a Date with a numeric offset dates the event too", func(t *testing.T) {
		body := `{"result":"OK","uuid":"u-1","transactionType":"DEBIT"}`

		event := pvHandleWith(t, provider, body, pvHeaders(body, "Tue, 14 Jul 2026 15:15:03 +0200"))

		if got := payments.EventOccurredAt(event); !got.Equal(pvNow) {
			t.Errorf("occurredAt = %s, want %s", got, pvNow)
		}
	})

	t.Run("occurredAt is when the gateway sent the delivery, not when it was processed", func(t *testing.T) {
		body := `{"result":"OK","uuid":"u-1","transactionType":"DEBIT"}`
		earlier := pvNow.Add(-10 * time.Second)

		event := pvHandleWith(t, provider, body, pvHeaders(body, signing.FormatDate(earlier)))

		if got := payments.EventOccurredAt(event); !got.Equal(earlier) {
			t.Errorf("occurredAt = %s, want the Date header's %s", got, earlier)
		}
	})

	t.Run("X-Date wins over Date, because a proxy may rewrite Date", func(t *testing.T) {
		body := `{"result":"OK","uuid":"u-1","transactionType":"DEBIT"}`
		headers := pvHeaders(body, signing.FormatDate(pvNow))
		headers["Date"] = "Mon, 01 Jan 2001 00:00:00 GMT"

		event := pvHandleWith(t, provider, body, headers)

		if got := payments.EventOccurredAt(event); !got.Equal(pvNow) {
			t.Errorf("occurredAt = %s, want the X-Date %s", got, pvNow)
		}
	})

	t.Run("with no usable scheduledAt the charge is reported as a payment, never as a renewal", func(t *testing.T) {
		// SubscriptionRenewed exists to say how long access is owed for; a renewal with an invented period end would
		// be worse than none, so the money is reported without the claim.
		unparseable := pvEvent[payments.PaymentSucceeded](t, pvHandleBody(t, provider,
			`{"result":"OK","uuid":"u-1","transactionType":"DEBIT","amount":"9.99","currency":"EUR",`+
				`"scheduleData":{"scheduleId":"SC-1","scheduleStatus":"ACTIVE","scheduledAt":"soon"}}`))
		pvAssertEqual(t, "subscriptionRef", unparseable.SubscriptionRef, "SC-1")
		pvAssertMoney(t, "amount", unparseable.Amount, "9.99", "EUR")

		absent := pvEvent[payments.PaymentSucceeded](t, pvHandleBody(t, provider,
			`{"result":"OK","uuid":"u-2","transactionType":"DEBIT","scheduleData":{"scheduleId":"SC-1","scheduleStatus":"ACTIVE"}}`))
		pvAssertEqual(t, "subscriptionRef", absent.SubscriptionRef, "SC-1")
		if absent.Amount != nil {
			t.Errorf("amount = %v, want none", *absent.Amount)
		}
	})

	t.Run("an amount in a currency that is not an ISO code is dropped rather than failing the delivery", func(t *testing.T) {
		// Java raised IllegalArgumentException out of handleWebhook here; the Go adapter keeps the verified fact and
		// leaves the amount unstated.
		event := pvEvent[payments.PaymentSucceeded](t, pvHandleBody(t, provider,
			`{"result":"OK","uuid":"u-1","transactionType":"DEBIT","amount":"9.99","currency":"eur"}`))

		if event.Amount != nil {
			t.Errorf("amount = %v, want none", *event.Amount)
		}
		pvAssertEqual(t, "paymentRef", event.PaymentRef, "u-1")
	})

	t.Run("no schedule status that is not cancelled or paused outranks the result", func(t *testing.T) {
		// An ERROR result on a schedule whose status is anything else is a failed scheduled charge.
		failed := pvEvent[payments.PaymentFailed](t, pvHandleBody(t, provider,
			`{"result":"ERROR","uuid":"u-1","transactionType":"DEBIT","message":"no funds","code":"51",`+
				`"scheduleData":{"scheduleId":"SC-9","scheduleStatus":"CREATE-PENDING"}}`))
		pvAssertEqual(t, "subscriptionStatus", failed.SubscriptionStatus, payments.StatusIncomplete)
		pvAssertEqual(t, "declineCode", failed.DeclineCode, "51")
	})
}

// ================================================================ webhook refusals

func TestPVWebhookRefusals(t *testing.T) {
	provider := pvProvider(t, pvNewGateway(t))
	success := fixtures.Bankart("notification-success.json")
	now := signing.FormatDate(pvNow)

	t.Run("an unsigned webhook is refused before anything is read", func(t *testing.T) {
		headers := pvHeaders(success, now)
		delete(headers, "X-Signature")

		refusal := pvRefusal(t, provider, success, headers)

		pvAssertEqual(t, "reason", refusal.Reason, "missing-signature-header")
		pvAssertEqual(t, "message", refusal.Message, "Notification carried no X-Signature header")
	})

	for _, blank := range []string{"", "   "} {
		t.Run(fmt.Sprintf("a signature of %q is treated as a missing one", blank), func(t *testing.T) {
			headers := pvHeaders(success, now)
			headers["X-Signature"] = blank

			refusal := pvRefusal(t, provider, success, headers)

			pvAssertEqual(t, "reason", refusal.Reason, "missing-signature-header")
			pvAssertEqual(t, "message", refusal.Message, "Notification carried no X-Signature header")
		})
	}

	t.Run("a webhook with no date is refused", func(t *testing.T) {
		headers := pvHeaders(success, now)
		delete(headers, "Date")
		delete(headers, "X-Date")

		refusal := pvRefusal(t, provider, success, headers)

		pvAssertEqual(t, "reason", refusal.Reason, "missing-date-header")
		pvAssertEqual(t, "message", refusal.Message, "Notification carried no Date or X-Date header")
	})

	for _, blank := range []string{"", "  "} {
		t.Run(fmt.Sprintf("an X-Date of %q is a missing date and does not fall back to Date", blank), func(t *testing.T) {
			headers := pvHeaders(success, now)
			headers["X-Date"] = blank

			refusal := pvRefusal(t, provider, success, headers)

			pvAssertEqual(t, "reason", refusal.Reason, "missing-date-header")
			pvAssertEqual(t, "message", refusal.Message, "Notification carried no Date or X-Date header")
		})
	}

	t.Run("a tampered body is refused with the component that failed named", func(t *testing.T) {
		headers := pvHeaders(success, now)
		tampered := strings.Replace(success, `"9.99"`, `"0.01"`, 1)
		if tampered == success {
			t.Fatal("the fixture no longer carries the amount the test tampers with")
		}

		pvAssertEqual(t, "reason", pvRefusal(t, provider, tampered, headers).Reason, "signature-mismatch")
	})

	t.Run("a signature made with another secret is refused", func(t *testing.T) {
		headers := pvHeadersSignedWith("another-secret", "POST", success, pvContentType, now, pvCallbackURI, now)

		pvAssertEqual(t, "reason", pvRefusal(t, provider, success, headers).Reason, "signature-mismatch")
	})

	t.Run("the method, the content type, the date and the uri are all part of what is signed", func(t *testing.T) {
		otherContentType := pvHeadersSignedWith(pvSecret, "POST", success, "text/plain", now, pvCallbackURI, now)
		otherContentType["Content-Type"] = pvContentType // signed as text/plain, delivered as JSON
		cases := map[string]map[string]string{
			"another method":       pvHeadersSignedWith(pvSecret, "PUT", success, pvContentType, now, pvCallbackURI, now),
			"another content type": otherContentType,
			"another uri":          pvHeadersSignedWith(pvSecret, "POST", success, pvContentType, now, "/elsewhere", now),
			"another date":         pvHeadersSignedWith(pvSecret, "POST", success, pvContentType, signing.FormatDate(pvNow.Add(5*time.Second)), pvCallbackURI, now),
		}
		for name, headers := range cases {
			if reason := pvRefusal(t, provider, success, headers).Reason; reason != "signature-mismatch" {
				t.Errorf("%s: reason = %q, want signature-mismatch", name, reason)
			}
		}
	})

	t.Run("a date outside the window is refused, in either direction", func(t *testing.T) {
		for name, at := range map[string]time.Time{
			"an hour old":           pvNow.Add(-time.Hour),
			"an hour in the future": pvNow.Add(time.Hour),
		} {
			refusal := pvRefusal(t, provider, success, pvHeaders(success, signing.FormatDate(at)))
			if refusal.Reason != "date-outside-window" {
				t.Errorf("%s: reason = %q, want date-outside-window", name, refusal.Reason)
			}
		}
	})

	t.Run("a date just inside the window is accepted", func(t *testing.T) {
		event := pvHandleWith(t, provider, success, pvHeaders(success, signing.FormatDate(pvNow.Add(-60*time.Second))))

		pvEvent[payments.PaymentSucceeded](t, event)
	})

	t.Run("an unparseable date is refused", func(t *testing.T) {
		refusal := pvRefusal(t, provider, success, pvHeaders(success, "yesterday afternoon"))

		pvAssertEqual(t, "reason", refusal.Reason, "date-unparseable")
	})

	t.Run("a date in a zone abbreviation other than GMT or UTC is refused rather than guessed at", func(t *testing.T) {
		refusal := pvRefusal(t, provider, success, pvHeaders(success, "Tue, 14 Jul 2026 13:15:03 PST"))

		pvAssertEqual(t, "reason", refusal.Reason, "date-unparseable")
	})

	t.Run("headers are found however the proxy in front cased them", func(t *testing.T) {
		body := `{"result":"OK","uuid":"u-1","transactionType":"DEBIT"}`
		original := pvHeaders(body, now)
		lowercased := map[string]string{
			"content-type": original["Content-Type"],
			"date":         original["Date"],
			"x-signature":  original["X-Signature"],
		}

		pvEvent[payments.PaymentSucceeded](t, pvHandleWith(t, provider, body, lowercased))
	})

	t.Run("a webhook with no Content-Type is verified against an empty one", func(t *testing.T) {
		body := `{"result":"OK","uuid":"u-1","transactionType":"DEBIT"}`
		headers := pvHeadersSignedWith(pvSecret, "POST", body, "", now, pvCallbackURI, now)
		delete(headers, "Content-Type")

		pvEvent[payments.PaymentSucceeded](t, pvHandleWith(t, provider, body, headers))
	})

	t.Run("a query string on the callback is part of the signed uri", func(t *testing.T) {
		body := `{"result":"OK","uuid":"u-1","transactionType":"DEBIT"}`
		uri := pvCallbackURI + "?order=17"
		headers := pvHeadersSignedWith(pvSecret, "POST", body, pvContentType, now, uri, now)

		webhook, err := payments.PostWebhook([]byte(body), uri, headers)
		if err != nil {
			t.Fatal(err)
		}
		event, err := provider.HandleWebhook(webhook)
		if err != nil {
			t.Fatal(err)
		}
		pvEvent[payments.PaymentSucceeded](t, event)

		// Delivered to the path alone, the same signature no longer covers what was received.
		other, err := payments.PostWebhook([]byte(body), pvCallbackURI, headers)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := provider.HandleWebhook(other); pvAs[*payments.WebhookVerificationError](t, err).Reason != "signature-mismatch" {
			t.Errorf("err = %v, want signature-mismatch", err)
		}
	})

	t.Run("a webhook that verifies but is not a notification becomes a provider error, not a bankart-shaped one", func(t *testing.T) {
		// Documented deliberate difference from Java, where a BankartNotificationException escaped the SPI.
		for name, body := range map[string]string{
			"not JSON":                   "this is not json",
			"an empty body":              "",
			"an array":                   "[1, 2]",
			"a field of the wrong shape": `{"result":"OK","uuid":"u-1","customer":"nobody"}`,
		} {
			event, err := provider.HandleWebhook(pvWebhook(t, body, pvHeaders(body, now)))

			if event != nil {
				t.Errorf("%s: produced the event %#v", name, event)
			}
			failure := pvPaymentFailure[*payments.ProviderError](t, err)
			if errors.As(err, new(*payments.WebhookVerificationError)) {
				t.Errorf("%s: a body that authenticated is not a verification failure", name)
			}
			pvAssertEqual(t, name+" provider", failure.Provider, "bankart")
			pvAssertEqual(t, name+" outcomeUnknown", failure.OutcomeUnknown, false)
			var notification *bankart.NotificationError
			if !errors.As(err, &notification) {
				t.Errorf("%s: the cause should be the NotificationError, got %v", name, err)
			}
		}
	})

	t.Run("a body is never read before the signature is checked", func(t *testing.T) {
		// Unauthenticated and unparseable: the refusal is about the signature, because verification comes first.
		headers := pvHeaders("garbage", now)
		headers["X-Signature"] = "AAAA"

		refusal := pvRefusal(t, provider, "garbage", headers)

		pvAssertEqual(t, "reason", refusal.Reason, "signature-mismatch")
	})

	t.Run("zero and invalid arguments are refused at the boundary", func(t *testing.T) {
		g := pvNewGateway(t)
		boundary := pvProvider(t, g)

		// A webhook that was never built carries no headers, so it is an unsigned one.
		event, err := boundary.HandleWebhook(payments.InboundWebhook{})
		if event != nil {
			t.Errorf("zero webhook produced %#v", event)
		}
		pvAssertEqual(t, "zero webhook reason", pvAs[*payments.WebhookVerificationError](t, err).Reason, "missing-signature-header")

		if _, err := payments.PostWebhook(nil, pvCallbackURI, nil); !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("a webhook with no body: err = %v, want payments.ErrInvalidArgument", err)
		}

		if _, err := boundary.StartCheckout(payments.PaymentIntent{}); !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("StartCheckout(zero) err = %v, want payments.ErrInvalidArgument", err)
		}
		if _, err := boundary.Refund(payments.RefundRequest{}); !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("Refund(zero) err = %v, want payments.ErrInvalidArgument", err)
		}
		for _, blank := range []string{"", " ", "\t\n"} {
			if _, err := boundary.Reconcile(blank); !errors.Is(err, payments.ErrInvalidArgument) {
				t.Errorf("Reconcile(%q) err = %v, want payments.ErrInvalidArgument", blank, err)
			}
			if _, err := boundary.CancelSubscription(blank, false); !errors.Is(err, payments.ErrInvalidArgument) {
				t.Errorf("CancelSubscription(%q) err = %v, want payments.ErrInvalidArgument", blank, err)
			}
			// A blank reference is refused before the unsupported capability is even considered.
			if _, err := boundary.CancelSubscription(blank, true); !errors.Is(err, payments.ErrInvalidArgument) {
				t.Errorf("CancelSubscription(%q, true) err = %v, want payments.ErrInvalidArgument", blank, err)
			}
		}
		g.expectNothing(t)
	})
}

// ================================================================ reconcile

func TestPVReconcile(t *testing.T) {
	t.Run("reconcile reads the schedule and maps its status", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubScheduleGet(fixtures.Bankart("schedule-get-active.json"))

		snapshot, err := pvProvider(t, g).Reconcile(pvScheduleID)
		if err != nil {
			t.Fatal(err)
		}

		request := g.only(t)
		pvAssertEqual(t, "method", request.Method, http.MethodGet)
		pvAssertEqual(t, "uri", request.URI, pvSchedulePath(pvScheduleID, "get"))
		pvAssertSignature(t, request, "GET", pvSchedulePath(pvScheduleID, "get"))
		pvAssertBasicAuth(t, request)
		pvAssertEqual(t, "request body", request.Body, "")

		pvAssertEqual(t, "subscriptionRef", snapshot.SubscriptionRef, pvScheduleID)
		pvAssertEqual(t, "status", snapshot.Status, payments.StatusActive)
		pvAssertTime(t, "currentPeriodEnd", snapshot.CurrentPeriodEnd, "2026-04-14T09:00:00Z")
		until, ok := snapshot.ActiveUntil()
		if !ok {
			t.Fatal("activeUntil is unknown, want the period end")
		}
		pvAssertTime(t, "activeUntil", until, "2026-04-14T09:00:00Z")
		pvAssertEqual(t, "customerRef", snapshot.CustomerRef, "b28d4e6f10c3a597e2d4")
		if !snapshot.ObservedAt.Equal(pvNow) {
			t.Errorf("observedAt = %s, want %s", snapshot.ObservedAt, pvNow)
		}
		pvAssertEqual(t, "cancelAtPeriodEnd", snapshot.CancelAtPeriodEnd, false)
		if !snapshot.EffectiveCancelDate.IsZero() {
			t.Errorf("effectiveCancelDate = %s, want none for a read", snapshot.EffectiveCancelDate)
		}
	})

	t.Run("a schedule id is escaped into its path segment", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stub(http.MethodGet, pvSchedulePath("SC%201%2F2", "get"), http.StatusOK, fixtures.Bankart("schedule-get-active.json"))

		snapshot, err := pvProvider(t, g).Reconcile("SC 1/2")
		if err != nil {
			t.Fatal(err)
		}
		pvAssertEqual(t, "uri", g.only(t).URI, pvSchedulePath("SC%201%2F2", "get"))
		pvAssertEqual(t, "subscriptionRef", snapshot.SubscriptionRef, "SC 1/2")
	})

	t.Run("every schedule status has a subscription status", func(t *testing.T) {
		cases := []struct {
			status bankart.ScheduleStatus
			want   payments.SubscriptionStatus
		}{
			{bankart.ScheduleActive, payments.StatusActive},
			{bankart.SchedulePaused, payments.StatusPaused},
			{bankart.ScheduleCancelled, payments.StatusCancelled},
			// Alive but not billing: not UNKNOWN, which is reserved for a status this SPI does not model, and not
			// CANCELLED, which would revoke access over something Bankart has not called terminal.
			{bankart.ScheduleError, payments.StatusPastDue},
			{bankart.ScheduleCreatePending, payments.StatusIncomplete},
			{bankart.ScheduleNonExisting, payments.StatusUnknown},
			{bankart.ScheduleUnknown, payments.StatusUnknown},
			{"", payments.StatusUnknown},
			{"SOMETHING-NEW", payments.StatusUnknown},
		}
		for _, c := range cases {
			if got := bankart.SubscriptionStatus(c.status); got != c.want {
				t.Errorf("SubscriptionStatus(%q) = %s, want %s", c.status, got, c.want)
			}
		}
	})

	t.Run("each status the gateway can name arrives as its subscription status", func(t *testing.T) {
		statuses := []struct {
			wire string
			want payments.SubscriptionStatus
		}{
			{bankart.ScheduleActive.Wire(), payments.StatusActive},
			{bankart.SchedulePaused.Wire(), payments.StatusPaused},
			{bankart.ScheduleCancelled.Wire(), payments.StatusCancelled},
			{bankart.ScheduleError.Wire(), payments.StatusPastDue},
			{bankart.ScheduleCreatePending.Wire(), payments.StatusIncomplete},
			{bankart.ScheduleNonExisting.Wire(), payments.StatusUnknown},
			{"A-STATUS-FROM-THE-FUTURE", payments.StatusUnknown},
		}
		for _, s := range statuses {
			g := pvNewGateway(t)
			g.stubScheduleGet(`{"success":true,"scheduleId":"` + pvScheduleID + `","newStatus":"` + s.wire + `"}`)

			snapshot, err := pvProvider(t, g).Reconcile(pvScheduleID)
			if err != nil {
				t.Fatalf("%s: %v", s.wire, err)
			}
			if snapshot.Status != s.want {
				t.Errorf("status %q reconciled to %s, want %s", s.wire, snapshot.Status, s.want)
			}
			if !snapshot.CurrentPeriodEnd.IsZero() || snapshot.CustomerRef != "" {
				t.Errorf("status %q: a bare answer has no period end or customer, got %+v", s.wire, snapshot)
			}
		}
	})

	t.Run("an unparseable scheduledAt is no period end rather than a wrong one", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubScheduleGet(`{"success":true,"newStatus":"ACTIVE","scheduledAt":"next tuesday"}`)

		snapshot, err := pvProvider(t, g).Reconcile(pvScheduleID)
		if err != nil {
			t.Fatal(err)
		}
		if !snapshot.CurrentPeriodEnd.IsZero() {
			t.Errorf("currentPeriodEnd = %s, want none", snapshot.CurrentPeriodEnd)
		}
		if _, ok := snapshot.ActiveUntil(); ok {
			t.Error("activeUntil should be unknown")
		}
	})

	t.Run("a registration is reported under either spelling the connector uses", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubScheduleGet(`{"success":true,"newStatus":"ACTIVE","registrationId":"reg-by-id"}`)

		snapshot, err := pvProvider(t, g).Reconcile(pvScheduleID)
		if err != nil {
			t.Fatal(err)
		}
		pvAssertEqual(t, "customerRef", snapshot.CustomerRef, "reg-by-id")
	})

	t.Run("a refused reconcile carries the schedule error code", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubScheduleGet(fixtures.Bankart("schedule-error-7040.json"))

		snapshot, err := pvProvider(t, g).Reconcile(pvScheduleID)

		pvAssertEqual(t, "snapshot", snapshot, payments.SubscriptionSnapshot{})
		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertContains(t, "message", failure.Message, "Unknown schedule for this connector")
		pvAssertContains(t, "message", failure.Message, "Could not read schedule "+pvScheduleID)
		pvAssertEqual(t, "code", failure.Code, "7040")
		pvAssertEqual(t, "provider", failure.Provider, "bankart")
		pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, false)
	})

	t.Run("a refusal with no message still reads", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubScheduleGet(`{"success":false,"newStatus":"PAUSED"}`)

		_, err := pvProvider(t, g).Reconcile(pvScheduleID)

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertContains(t, "message", failure.Message, "no reason given")
		pvAssertEqual(t, "code", failure.Code, "")
	})

	t.Run("a transport failure while reading is outcome unknown", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubReset(http.MethodGet, pvSchedulePath(pvScheduleID, "get"))

		_, err := pvProvider(t, g).Reconcile(pvScheduleID)

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		if !failure.OutcomeUnknown {
			t.Error("a read that got no answer must be outcome unknown")
		}
	})

	t.Run("a 503 that is not JSON leaves the schedule's state unknown", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stub(http.MethodGet, pvSchedulePath(pvScheduleID, "get"), http.StatusServiceUnavailable, "maintenance")

		_, err := pvProvider(t, g).Reconcile(pvScheduleID)

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, true)
		pvAssertEqual(t, "http status", pvAs[*bankart.APIError](t, err).HTTPStatus, http.StatusServiceUnavailable)
	})

	t.Run("an answer with a field of the wrong shape is a provider error", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubScheduleGet(`{"success":true,"scheduleId":{"nested":true},"newStatus":["ACTIVE"]}`)

		_, err := pvProvider(t, g).Reconcile(pvScheduleID)

		pvPaymentFailure[*payments.ProviderError](t, err)
	})
}

// ================================================================ cancellation

func TestPVCancel(t *testing.T) {
	t.Run("cancel ends the schedule immediately", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubScheduleCancel(fixtures.Bankart("schedule-cancelled.json"))

		snapshot, err := pvProvider(t, g).CancelSubscription(pvScheduleID, false)
		if err != nil {
			t.Fatal(err)
		}

		request := g.only(t)
		pvAssertEqual(t, "method", request.Method, http.MethodPost)
		pvAssertEqual(t, "uri", request.URI, pvSchedulePath(pvScheduleID, "cancel"))
		pvAssertEqual(t, "body", request.Body, "{}")
		pvAssertSignature(t, request, "POST", pvSchedulePath(pvScheduleID, "cancel"))

		pvAssertEqual(t, "subscriptionRef", snapshot.SubscriptionRef, pvScheduleID)
		pvAssertEqual(t, "status", snapshot.Status, payments.StatusCancelled)
		if !snapshot.EffectiveCancelDate.Equal(pvNow) {
			t.Errorf("effectiveCancelDate = %s, want now, %s", snapshot.EffectiveCancelDate, pvNow)
		}
		if !snapshot.CurrentPeriodEnd.IsZero() {
			t.Errorf("a cancelled schedule answers with no next charge, got %s", snapshot.CurrentPeriodEnd)
		}
		if !snapshot.ObservedAt.Equal(pvNow) {
			t.Errorf("observedAt = %s, want %s", snapshot.ObservedAt, pvNow)
		}
		pvAssertEqual(t, "cancelAtPeriodEnd", snapshot.CancelAtPeriodEnd, false)
	})

	t.Run("cancelling at period end is refused by name, not approximated by cancelling now", func(t *testing.T) {
		g := pvNewGateway(t)

		snapshot, err := pvProvider(t, g).CancelSubscription(pvScheduleID, true)

		pvAssertEqual(t, "snapshot", snapshot, payments.SubscriptionSnapshot{})
		unsupported := pvPaymentFailure[*payments.UnsupportedCapabilityError](t, err)
		pvAssertEqual(t, "capability", unsupported.Capability, payments.CapabilityCancelAtPeriodEnd)
		pvAssertEqual(t, "provider", unsupported.Provider, "bankart")
		pvAssertContains(t, "message", err.Error(), "CANCEL_AT_PERIOD_END")
		g.expectNothing(t)
	})

	t.Run("a refused cancel is raised with the gateway's code", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubScheduleCancel(fixtures.Bankart("schedule-error-7070.json"))

		snapshot, err := pvProvider(t, g).CancelSubscription(pvScheduleID, false)

		pvAssertEqual(t, "snapshot", snapshot, payments.SubscriptionSnapshot{})
		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertEqual(t, "code", failure.Code, "7070")
		pvAssertContains(t, "message", failure.Message, "Could not cancel schedule "+pvScheduleID)
		pvAssertContains(t, "message", failure.Message, "does not allow this operation")
	})

	t.Run("a transport failure while cancelling is outcome unknown", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubReset(http.MethodPost, pvSchedulePath(pvScheduleID, "cancel"))

		_, err := pvProvider(t, g).CancelSubscription(pvScheduleID, false)

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		if !failure.OutcomeUnknown {
			t.Error("a cancellation that got no answer may have happened, so the outcome must be unknown")
		}
	})
}

// ================================================================ refunds

func TestPVRefund(t *testing.T) {
	partial := func(t *testing.T, paymentRef, amount string) payments.RefundRequest {
		t.Helper()
		request, err := payments.PartialRefund(paymentRef, pvMoney(t, amount, "EUR"))
		if err != nil {
			t.Fatal(err)
		}
		return request
	}

	t.Run("a partial refund sends the documented body", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("refund", `{"success":true,"uuid":"rf-1","returnType":"FINISHED","paymentMethod":"Creditcard"}`)

		receipt, err := pvProvider(t, g).Refund(partial(t, "bcdef23456bcdef23456", "4.99").WithMerchantReference("refund-1"))
		if err != nil {
			t.Fatal(err)
		}

		request := g.only(t)
		pvAssertEqual(t, "uri", request.URI, pvTransactionPath("refund"))
		pvAssertSignature(t, request, "POST", pvTransactionPath("refund"))
		pvAssertEqual(t, "body", request.Body,
			`{"merchantTransactionId":"refund-1","referenceUuid":"bcdef23456bcdef23456","amount":"4.99","currency":"EUR"}`)

		pvAssertEqual(t, "refundRef", receipt.RefundRef, "rf-1")
		pvAssertEqual(t, "paymentRef", receipt.PaymentRef, "bcdef23456bcdef23456")
		pvAssertMoney(t, "amount", &receipt.Amount, "4.99", "EUR")
		pvAssertEqual(t, "pending", receipt.Pending, false)
		if !receipt.AcceptedAt.Equal(pvNow) {
			t.Errorf("acceptedAt = %s, want %s", receipt.AcceptedAt, pvNow)
		}
	})

	t.Run("a refund the gateway has taken but not settled is reported as pending", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("refund", `{"success":true,"uuid":"rf-2","returnType":"PENDING"}`)

		receipt, err := pvProvider(t, g).Refund(partial(t, "ref", "1.00").WithMerchantReference("refund-2"))
		if err != nil {
			t.Fatal(err)
		}
		pvAssertEqual(t, "pending", receipt.Pending, true)
	})

	t.Run("a full refund is refused: Bankart's refund requires an explicit amount", func(t *testing.T) {
		g := pvNewGateway(t)
		full, err := payments.FullRefund("ref")
		if err != nil {
			t.Fatal(err)
		}

		receipt, err := pvProvider(t, g).Refund(full.WithMerchantReference("refund-1"))

		pvAssertEqual(t, "receipt", receipt, payments.RefundReceipt{})
		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertContains(t, "message", failure.Message, "explicit amount")
		pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, false)
		g.expectNothing(t)
	})

	t.Run("a refund without a merchant reference is refused", func(t *testing.T) {
		g := pvNewGateway(t)
		provider := pvProvider(t, g)

		for _, reference := range []string{"", "   "} {
			_, err := provider.Refund(partial(t, "ref", "1.00").WithMerchantReference(reference))

			failure := pvPaymentFailure[*payments.ProviderError](t, err)
			pvAssertContains(t, "message", failure.Message, "merchantTransactionId")
		}
		g.expectNothing(t)
	})

	t.Run("a refused refund is a decline", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("refund", `{"success":false,"uuid":"rf-3","returnType":"ERROR","errors":[{"errorMessage":"Already refunded","errorCode":3005}]}`)

		receipt, err := pvProvider(t, g).Refund(partial(t, "ref", "1.00").WithMerchantReference("refund-3"))

		pvAssertEqual(t, "receipt", receipt, payments.RefundReceipt{})
		declined := pvPaymentFailure[*payments.DeclinedError](t, err)
		pvAssertEqual(t, "declineCode", declined.DeclineCode, "3005")
		pvAssertEqual(t, "provider", declined.Provider, "bankart")
		pvAssertContains(t, "message", declined.Message, "Already refunded")
	})

	t.Run("a refund rejected as a request becomes a provider error with the gateway's code", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("refund", `{"success":false,"errorMessage":"Invalid signature","errorCode":1004}`)

		_, err := pvProvider(t, g).Refund(partial(t, "ref", "1.00").WithMerchantReference("refund-4"))

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertEqual(t, "code", failure.Code, "1004")
	})

	t.Run("a transport failure while refunding is outcome unknown", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubReset(http.MethodPost, pvTransactionPath("refund"))

		_, err := pvProvider(t, g).Refund(partial(t, "ref", "1.00").WithMerchantReference("refund-5"))

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		if !failure.OutcomeUnknown {
			t.Error("a refund that got no answer may have been paid, so retrying it blind could pay the buyer twice")
		}
	})

	t.Run("an amount the gateway cannot take is refused before it is sent", func(t *testing.T) {
		g := pvNewGateway(t)
		request := payments.RefundRequest{
			PaymentRef:        "ref",
			Amount:            &payments.Money{Amount: payments.MustDecimal("1.0001"), Currency: "EUR"},
			MerchantReference: "refund-6",
		}

		_, err := pvProvider(t, g).Refund(request)

		if !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("err = %v, want payments.ErrInvalidArgument", err)
		}
		g.expectNothing(t)
	})

	t.Run("an accepted refund the gateway gave no uuid for is an unknown outcome", func(t *testing.T) {
		g := pvNewGateway(t)
		g.stubTransaction("refund", `{"success":true,"returnType":"FINISHED"}`)

		_, err := pvProvider(t, g).Refund(partial(t, "ref", "1.00").WithMerchantReference("refund-7"))

		failure := pvPaymentFailure[*payments.ProviderError](t, err)
		pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, true)
	})
}

// ================================================================ concurrency

func TestPVProviderIsSafeForConcurrentUse(t *testing.T) {
	g := pvNewGateway(t)
	g.stubTransaction("debit", pvRedirect)
	g.stubScheduleGet(fixtures.Bankart("schedule-get-active.json"))
	provider := pvProvider(t, g)
	body := fixtures.Bankart("notification-success.json")
	headers := pvHeaders(body, signing.FormatDate(pvNow))
	intent := pvPlain(t, "order-1", "1.00")

	var wg sync.WaitGroup
	errs := make(chan error, 3*8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := provider.StartCheckout(intent)
			errs <- err
			_, err = provider.Reconcile(pvScheduleID)
			errs <- err
			webhook, err := payments.PostWebhook([]byte(body), pvCallbackURI, headers)
			if err == nil {
				_, err = provider.HandleWebhook(webhook)
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent call failed: %v", err)
		}
	}
}
