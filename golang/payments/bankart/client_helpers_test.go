package bankart_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

// The client tests run against a local stand-in for the gateway. Everything is exercised against recorded wire
// shapes rather than the live gateway: a payments API has no test path that is free of consequences, and a suite
// that needs credentials is a suite that stops running.
//
// The stand-in records each request exactly as it arrived (method, request URI as transmitted, headers, body bytes)
// so the tests can assert the wire, not just the Go values that produced it.

const (
	clAPIKey   = "test-api-key"
	clUsername = "anyApiUser"
	clPassword = "myPassword"
)

// clWireNow is the instant every signing client in these tests believes it to be.
var clWireNow = time.Date(2026, time.July, 14, 13, 15, 3, 0, time.UTC)

// clRecorded is one request as the gateway saw it.
type clRecorded struct {
	Method string
	// URI is the request URI as transmitted: the escaped path plus the query, if any.
	URI    string
	Header http.Header
	Body   []byte
}

// clScripted is one scripted answer.
type clScripted struct {
	Status int
	Body   string
	// Delay holds the answer back, ending early if the client gives up.
	Delay time.Duration
	// Reset closes the connection without answering.
	Reset bool
	// Truncate promises more body than it delivers and then closes the connection.
	Truncate bool
}

type clGateway struct {
	t      *testing.T
	server *httptest.Server

	mu        sync.Mutex
	requests  []clRecorded
	scripts   map[string]clScripted
	unmatched []string
}

func clNewGateway(t *testing.T) *clGateway {
	t.Helper()
	g := &clGateway{t: t, scripts: map[string]clScripted{}}
	g.server = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.server.Close)
	return g
}

func (g *clGateway) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	g.mu.Lock()
	g.requests = append(g.requests, clRecorded{Method: r.Method, URI: r.RequestURI, Header: r.Header.Clone(), Body: body})
	script, ok := g.scripts[r.Method+" "+r.RequestURI]
	if !ok {
		g.unmatched = append(g.unmatched, r.Method+" "+r.RequestURI)
	}
	g.mu.Unlock()

	if !ok {
		http.Error(w, "no stub for "+r.Method+" "+r.RequestURI, http.StatusNotFound)
		return
	}
	if script.Delay > 0 {
		select {
		case <-time.After(script.Delay):
		case <-r.Context().Done():
			return
		}
	}
	if script.Reset || script.Truncate {
		conn, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		if script.Truncate {
			_, _ = fmt.Fprintf(buffer, "HTTP/1.1 200 OK\r\nContent-Length: 4096\r\nConnection: close\r\n\r\n{\"success\":")
			_ = buffer.Flush()
		}
		_ = conn.Close()
		return
	}
	status := script.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, script.Body)
}

// stub scripts the answer to one method and request URI, exactly as transmitted.
func (g *clGateway) stub(method, uri string, script clScripted) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.scripts[method+" "+uri] = script
}

// ok scripts a 200 answer.
func (g *clGateway) ok(method, uri, body string) {
	g.stub(method, uri, clScripted{Status: 200, Body: body})
}

func (g *clGateway) apiPath(suffix string) string { return "/api/v3" + suffix }

func (g *clGateway) transactionPath(operation string) string {
	return g.apiPath("/transaction/" + clAPIKey + "/" + operation)
}

func (g *clGateway) schedulePath(suffix string) string {
	return g.apiPath("/schedule/" + clAPIKey + "/" + suffix)
}

func (g *clGateway) statusPath(operation, identifier string) string {
	return g.apiPath("/status/" + clAPIKey + "/" + operation + "/" + identifier)
}

func (g *clGateway) optionsPath(name string) string {
	return g.apiPath("/options/" + clAPIKey + "/" + name)
}

// stubTransaction scripts a 200 answer to POST /transaction/{apiKey}/{operation}.
func (g *clGateway) stubTransaction(operation, body string) {
	g.ok(http.MethodPost, g.transactionPath(operation), body)
}

func (g *clGateway) baseURL() string { return g.server.URL + "/api/v3" }

func (g *clGateway) config(t *testing.T) bankart.Config {
	t.Helper()
	config, err := bankart.ConfigOf(g.baseURL(), clAPIKey, clUsername, clPassword)
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func (g *clGateway) signingConfig(t *testing.T) bankart.Config {
	return g.config(t).WithSharedSecret(clSecret)
}

func clBuild(t *testing.T, config bankart.Config) *bankart.Client {
	t.Helper()
	client, err := bankart.NewClientWith(config, &http.Client{}, bankart.FixedClock(clWireNow))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// client is a signing client with a fixed clock.
func (g *clGateway) client(t *testing.T) *bankart.Client { return clBuild(t, g.signingConfig(t)) }

// unsignedClient has no shared secret, so it sends no signature headers.
func (g *clGateway) unsignedClient(t *testing.T) *bankart.Client { return clBuild(t, g.config(t)) }

func (g *clGateway) recorded() []clRecorded {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]clRecorded(nil), g.requests...)
}

// only is the single request the gateway saw, failing the test if there was any other number.
func (g *clGateway) only(t *testing.T) clRecorded {
	t.Helper()
	requests := g.recorded()
	if len(requests) != 1 {
		t.Fatalf("the gateway saw %d requests, want exactly 1: %v", len(requests), requests)
	}
	return requests[0]
}

func (g *clGateway) reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = nil
	g.unmatched = nil
}

// noRequests asserts that nothing at all reached the gateway.
func (g *clGateway) noRequests(t *testing.T) {
	t.Helper()
	if requests := g.recorded(); len(requests) != 0 {
		t.Fatalf("the gateway saw %d requests, want none: %v", len(requests), requests)
	}
}

// clAssertBasicAuth checks Basic auth exactly as the docs spell it out: base64 of username:password.
func clAssertBasicAuth(t *testing.T, r clRecorded) {
	t.Helper()
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(clUsername+":"+clPassword))
	if got := r.Header.Get("Authorization"); got != want {
		t.Errorf("Authorization = %q, want %q", got, want)
	}
}

// clAssertSignature recomputes the signature from what was actually transmitted. This is the assertion that would
// catch a body serialised one way and hashed another, the failure mode the gateway reports only as "1004 Invalid
// signature".
func clAssertSignature(t *testing.T, r clRecorded, method, uri string) {
	t.Helper()
	if r.Method != method {
		t.Errorf("method = %q, want %q", r.Method, method)
	}
	if r.URI != uri {
		t.Errorf("request URI = %q, want %q", r.URI, uri)
	}
	date := r.Header.Get("X-Date")
	if date == "" {
		t.Fatal("X-Date is always sent; the docs give it precedence over Date")
	}
	if got := r.Header.Get("Date"); got != date {
		t.Errorf("Date = %q, want the X-Date value %q", got, date)
	}
	if want := signing.FormatDate(clWireNow); date != want {
		t.Errorf("X-Date = %q, want the fixed clock's %q", date, want)
	}
	signer, err := signing.NewSigner(clSecret)
	if err != nil {
		t.Fatal(err)
	}
	if want := signer.Sign(method, r.Body, clContentType, date, uri); r.Header.Get("X-Signature") != want {
		t.Errorf("X-Signature = %q, want %q (recomputed from the transmitted body)", r.Header.Get("X-Signature"), want)
	}
	// Go transmits the header byte for byte as set, which is what the gateway will hash.
	if got := r.Header.Get("Content-Type"); got != clContentType {
		t.Errorf("Content-Type = %q, want %q", got, clContentType)
	}
}

// clJSON decodes a recorded body for field-by-field assertions, keeping numbers exact.
func clJSON(t *testing.T, body []byte) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var out map[string]any
	if err := decoder.Decode(&out); err != nil {
		t.Fatalf("the request body is not a JSON object: %v\n%s", err, body)
	}
	return out
}

// clLookup walks a decoded body along path, reporting whether every step was present.
func clLookup(m map[string]any, path ...string) (any, bool) {
	var current any = m
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		if current, ok = object[key]; !ok {
			return nil, false
		}
	}
	return current, true
}

func clHas(m map[string]any, path ...string) bool {
	_, ok := clLookup(m, path...)
	return ok
}

// clText is the string under path, failing the test if it is absent or not a JSON string.
func clText(t *testing.T, m map[string]any, path ...string) string {
	t.Helper()
	value, ok := clLookup(m, path...)
	if !ok {
		t.Fatalf("%s is absent from the request body %v", strings.Join(path, "."), m)
	}
	text, isString := value.(string)
	if !isString {
		t.Fatalf("%s = %v (%T), want a JSON string", strings.Join(path, "."), value, value)
	}
	return text
}

// clNumber is the JSON number under path as text.
func clNumber(t *testing.T, m map[string]any, path ...string) string {
	t.Helper()
	value, ok := clLookup(m, path...)
	if !ok {
		t.Fatalf("%s is absent from the request body %v", strings.Join(path, "."), m)
	}
	number, isNumber := value.(json.Number)
	if !isNumber {
		t.Fatalf("%s = %v (%T), want a JSON number", strings.Join(path, "."), value, value)
	}
	return number.String()
}

func clBool(t *testing.T, m map[string]any, path ...string) bool {
	t.Helper()
	value, ok := clLookup(m, path...)
	if !ok {
		t.Fatalf("%s is absent from the request body %v", strings.Join(path, "."), m)
	}
	flag, isBool := value.(bool)
	if !isBool {
		t.Fatalf("%s = %v (%T), want a JSON boolean", strings.Join(path, "."), value, value)
	}
	return flag
}

func clWantText(t *testing.T, m map[string]any, want string, path ...string) {
	t.Helper()
	if got := clText(t, m, path...); got != want {
		t.Errorf("%s = %q, want %q", strings.Join(path, "."), got, want)
	}
}

func clAmount(text string) payments.Decimal { return payments.MustDecimal(text) }

func clIntPtr(v int) *int { return &v }

// clMust is for setup that cannot fail unless the test itself is wrong: a failure panics, which fails the test with
// the cause on top.
func clMust[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// clFinished is the shape every successful transaction answer shares.
const clFinished = `{
  "success": true,
  "uuid": "7f3c91e2a4d05b8e6c15",
  "purchaseId": "20260321-7f3c91e2a4d05b8e6c15",
  "returnType": "FINISHED",
  "paymentMethod": "Creditcard"
}`

// clAnyDebit is a minimal valid debit.
func clAnyDebit(t *testing.T) bankart.PaymentRequest {
	t.Helper()
	return clMust(bankart.NewPaymentRequestBuilder("tx", clAmount("9.99"), "EUR").Build())
}

// clRoundTripFunc adapts a function to an http.RoundTripper.
type clRoundTripFunc func(*http.Request) (*http.Response, error)

func (f clRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// clFailingClient is a client whose transport always fails with err, and counts the attempts.
func clFailingClient(t *testing.T, config bankart.Config, err error, attempts *int) *bankart.Client {
	t.Helper()
	transport := clRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		*attempts++
		return nil, &url.Error{Op: r.Method, URL: r.URL.String(), Err: err}
	})
	client, buildErr := bankart.NewClientWith(config, &http.Client{Transport: transport}, bankart.FixedClock(clWireNow))
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return client
}

// clFixedAnswer is a client whose gateway gives every request the same answer.
func clFixedAnswer(t *testing.T, answer clScripted) *bankart.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(answer.Status)
		_, _ = io.WriteString(w, answer.Body)
	}))
	t.Cleanup(server.Close)
	return clBuild(t, bankart.Config{
		BaseURL: server.URL + "/api/v3", APIKey: clAPIKey, Username: clUsername, Password: clPassword, Timeout: 5 * time.Second,
	})
}
