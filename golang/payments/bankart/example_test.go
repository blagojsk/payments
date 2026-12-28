package bankart_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

// The examples in this file are the code blocks of README.md. Those that need a network or credentials have no
// "Output" comment, so they are compiled and never run; the rest run offline and their output is checked.

// orderStore is whatever persists the consumer's orders.
type orderStore interface {
	MarkAwaitingPayment(orderRef, checkoutRef string) error
}

// ledger is whatever durably records the consumer's payment events.
type ledger interface {
	Record(event payments.Event) error
}

// newProvider builds Bankart as a payments.Provider on the prod connector. Build it once and share it.
func newProvider() (*bankart.PaymentProvider, error) {
	config, err := bankart.ProductionConfig("test-api-key", "my-api-user", "my-api-password", "test-shared-secret")
	if err != nil {
		return nil, err
	}
	client, err := bankart.NewClient(config)
	if err != nil {
		return nil, err
	}
	verifier, err := bankart.NewNotificationVerifier(config.SharedSecret)
	if err != nil {
		return nil, err
	}
	return bankart.NewPaymentProvider(client, verifier)
}

func ExampleNewPaymentProvider() {
	provider, err := newProvider()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(provider.ID())
	fmt.Println("refunds:", payments.Supports(provider, payments.CapabilityRefund))
	fmt.Println("cancel at period end:", payments.Supports(provider, payments.CapabilityCancelAtPeriodEnd))
	// Output:
	// bankart
	// refunds: true
	// cancel at period end: false
}

// beginCheckout starts a one-off hosted checkout and returns where to send the buyer.
func beginCheckout(provider payments.Provider, orders orderStore, orderRef string) (string, error) {
	amount, err := payments.MoneyOf("9.99", "EUR")
	if err != nil {
		return "", err
	}
	intent, err := payments.NewIntentBuilder(orderRef).
		Amount(amount).
		Description("Example Product").
		URLs("https://shop.example/checkout/success",
			"https://shop.example/checkout/cancel",
			"https://shop.example/checkout/error",
			"https://shop.example/payments/bankart/callback").
		Build()
	if err != nil {
		return "", err
	}
	target, err := provider.StartCheckout(intent)
	if err != nil {
		return "", err
	}
	// Persist this BEFORE redirecting. The webhook that decides whether the payment happened arrives
	// independently of the buyer's browser, and may well arrive first.
	if err := orders.MarkAwaitingPayment(orderRef, target.CheckoutRef); err != nil {
		return "", err
	}
	return target.RedirectURL, nil
}

// checkoutHandler is an HTTP handler around beginCheckout.
func checkoutHandler(provider payments.Provider, orders orderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		redirectURL, err := beginCheckout(provider, orders, r.PathValue("order"))
		if err != nil {
			http.Error(w, "the payment could not be started", http.StatusBadGateway)
			return
		}
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	}
}

func ExamplePaymentProvider_StartCheckout() {
	provider, err := newProvider()
	if err != nil {
		fmt.Println(err)
		return
	}
	var orders orderStore // your own store
	mux := http.NewServeMux()
	mux.Handle("POST /checkout/{order}", checkoutHandler(provider, orders))
	_ = http.ListenAndServe(":8080", mux)
}

// beginSubscription starts a recurring hosted checkout: a monthly charge, first taken on the day of the checkout.
func beginSubscription(provider payments.Provider, orders orderStore, orderRef string) (string, error) {
	amount, err := payments.MoneyOf("9.99", "EUR")
	if err != nil {
		return "", err
	}
	intent, err := payments.NewIntentBuilder(orderRef).
		Amount(amount).
		Recurrence(payments.Monthly()).
		Description("Example Product, monthly").
		URLs("https://shop.example/checkout/success",
			"https://shop.example/checkout/cancel",
			"https://shop.example/checkout/error",
			"https://shop.example/payments/bankart/callback").
		Build()
	if err != nil {
		return "", err
	}
	target, err := provider.StartCheckout(intent)
	if err != nil {
		return "", err
	}
	if err := orders.MarkAwaitingPayment(orderRef, target.CheckoutRef); err != nil {
		return "", err
	}
	return target.RedirectURL, nil
}

func ExamplePaymentProvider_StartCheckout_recurring() {
	provider, err := newProvider()
	if err != nil {
		fmt.Println(err)
		return
	}
	var orders orderStore // your own store
	redirectURL, err := beginSubscription(provider, orders, "order-2026-0002")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(redirectURL)
}

// webhookHandler serves any provider behind the SPI.
func webhookHandler(provider payments.Provider, events ledger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The RAW bytes, exactly as received. Never decode and re-encode them first.
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "unreadable body", http.StatusBadRequest)
			return
		}
		headers := make(map[string]string, len(r.Header))
		for name := range r.Header {
			headers[name] = r.Header.Get(name)
		}
		// RequestURI is the path plus the query string, as the gateway called it.
		webhook, err := payments.PostWebhook(body, r.URL.RequestURI(), headers)
		if err != nil {
			http.Error(w, "unusable request", http.StatusBadRequest)
			return
		}

		event, err := provider.HandleWebhook(webhook)
		var unverified *payments.WebhookVerificationError
		if errors.As(err, &unverified) {
			// Not authenticated: change nothing, answer non-2xx.
			http.Error(w, "not authenticated", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "could not be handled", http.StatusInternalServerError)
			return
		}

		// Persist FIRST, acknowledge SECOND. Acknowledging before the state is durable turns a crash into a
		// payment you will never hear about again.
		if err := events.Record(event); err != nil {
			http.Error(w, "could not be recorded", http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, payments.Acknowledgement(event))
	}
}

// memoryLedger records events in memory; a real one writes to a database.
type memoryLedger struct{ events []payments.Event }

func (l *memoryLedger) Record(event payments.Event) error {
	l.events = append(l.events, event)
	return nil
}

// signedCallback is a callback as the gateway would deliver it: JSON, signed with the connector's shared secret
// over the path and query of the callback URL.
func signedCallback(now time.Time, sharedSecret string) *http.Request {
	body := []byte(`{"result":"OK","uuid":"7f3c91e2a4d05b8e6c15","merchantTransactionId":"order-2026-0001",` +
		`"transactionType":"DEBIT","amount":"9.99","currency":"EUR"}`)
	const contentType = "application/json; charset=utf-8"
	const requestURI = "/payments/bankart/callback?order=1"
	date := signing.FormatDate(now)

	signer, err := signing.NewSigner(sharedSecret)
	if err != nil {
		panic(err)
	}
	request := httptest.NewRequest(http.MethodPost, requestURI, bytes.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("X-Date", date)
	request.Header.Set("X-Signature", signer.Sign("POST", body, contentType, date, requestURI))
	return request
}

func ExamplePaymentProvider_HandleWebhook() {
	// A fixed clock, so that the callback is inside the verifier's 60 second window whenever this runs.
	now := time.Date(2026, 7, 14, 13, 15, 3, 0, time.UTC)
	clock := bankart.FixedClock(now)

	config, _ := bankart.ProductionConfig("test-api-key", "my-api-user", "my-api-password", "test-shared-secret")
	client, _ := bankart.NewClientWith(config, http.DefaultClient, clock)
	verifier, _ := bankart.NewNotificationVerifierWith(config.SharedSecret, signing.SHA512, bankart.DefaultMaxSkew, clock)
	provider, _ := bankart.NewPaymentProviderWithClock(client, verifier, clock)

	events := &memoryLedger{}
	handler := webhookHandler(provider, events)

	// Delivered as signed: authenticated, recorded, acknowledged.
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, signedCallback(now, "test-shared-secret"))
	fmt.Println(response.Code, response.Body.String())
	for _, event := range events.events {
		fmt.Printf("%T %s\n", event, payments.EventID(event))
	}

	// Signed with another secret: refused, and nothing recorded.
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, signedCallback(now, "not-the-shared-secret"))
	fmt.Println(response.Code, len(events.events))
	// Output:
	// 200 OK
	// payments.PaymentSucceeded 7f3c91e2a4d05b8e6c15
	// 401 1
}

// apply is the consumer's own handling of one event: a type switch over the closed family. Go cannot enforce an
// exhaustive switch, so keep a default for the day a new event appears.
func apply(event payments.Event) string {
	switch e := event.(type) {
	case payments.PaymentSucceeded:
		if subscription, ok := e.Subscription(); ok {
			return "a cycle of " + subscription + " was paid"
		}
		return "order " + e.MerchantReference + " was paid"
	case payments.PaymentFailed:
		return "an attempt failed with " + e.DeclineCode + ": keep access, a retry may follow"
	case payments.CheckoutCompleted:
		return "checkout " + e.CheckoutRef + " completed"
	case payments.SubscriptionCreated:
		return "subscription " + e.SubscriptionRef + " started"
	case payments.SubscriptionRenewed:
		return "subscription " + e.SubscriptionRef + " is paid until " + e.CurrentPeriodEnd.Format(time.DateOnly)
	case payments.SubscriptionCancelled:
		if e.EndsAtPeriodEnd() {
			return "access is owed until " + e.EffectiveAt.Format(time.DateOnly)
		}
		return "access ends now"
	case payments.DunningExhausted:
		return "retries are over: revoke access"
	case payments.Refunded:
		return "refund " + e.RefundRef + " recorded"
	case payments.UnknownEvent:
		// Verified but not modelled: keep the raw payload, it is an audit fact.
		return "kept " + e.Header.RawPayload
	default:
		// SubscriptionPlanChanged, SubscriptionExpired, TrialStarted, TrialEnding, ChargebackOpened,
		// ChargebackReversed: record them, they are facts.
		return fmt.Sprintf("recorded %T", e)
	}
}

func ExamplePaymentProvider_HandleWebhook_events() {
	header, _ := payments.NewHeaderBuilder("evt-1", "bankart", time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)).Build()

	succeeded, _ := payments.NewPaymentSucceededBuilder(header, "pay-1").MerchantReference("order-2026-0001").Build()
	fmt.Println(apply(succeeded))

	renewed, _ := payments.NewSubscriptionRenewedBuilder(header, "SC-1", payments.StatusActive,
		time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)).Build()
	fmt.Println(apply(renewed))

	cancelled, _ := payments.NewSubscriptionCancelledBuilder(header, "SC-1", payments.StatusActive,
		payments.TimingAtPeriodEnd, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)).Build()
	fmt.Println(apply(cancelled))

	trial, _ := payments.NewTrialEndingBuilder(header, "SC-1", time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)).Build()
	fmt.Println(apply(trial))
	// Output:
	// order order-2026-0001 was paid
	// subscription SC-1 is paid until 2026-12-02
	// access is owed until 2026-12-02
	// recorded payments.TrialEnding
}

// classify says what to do about an error from the SPI.
func classify(err error) string {
	var declined *payments.DeclinedError
	var provider *payments.ProviderError
	var unsupported *payments.UnsupportedCapabilityError
	var unverified *payments.WebhookVerificationError
	switch {
	case err == nil:
		return "ok"
	case errors.As(err, &declined):
		return "declined, tell the buyer (code " + declined.DeclineCode + ")"
	case errors.As(err, &provider) && provider.OutcomeUnknown:
		return "outcome unknown: ask, never repeat"
	case errors.As(err, &provider):
		return "rejected (code " + provider.Code + "): safe to correct and retry"
	case errors.As(err, &unsupported):
		return "unsupported: " + string(unsupported.Capability)
	case errors.As(err, &unverified):
		return "not authenticated: " + unverified.Reason
	case errors.Is(err, payments.ErrPayment):
		return "some other payment failure"
	}
	return "not a payment failure"
}

func Example_errors() {
	fmt.Println(classify(&payments.DeclinedError{Message: "declined", Provider: "bankart", DeclineCode: "2003"}))
	fmt.Println(classify(&payments.ProviderError{Message: "timed out", Provider: "bankart", OutcomeUnknown: true}))
	fmt.Println(classify(&payments.ProviderError{Message: "bad request", Provider: "bankart", Code: "1002"}))
	fmt.Println(classify(payments.NewUnsupportedCapabilityError("bankart", payments.CapabilityCancelAtPeriodEnd)))
	fmt.Println(classify(&payments.WebhookVerificationError{Message: "no", Provider: "bankart", Reason: "signature-mismatch"}))
	fmt.Println(classify(errors.New("disk full")))

	// Everything an adapter raises matches payments.ErrPayment; everything Bankart-shaped matches bankart.ErrBankart.
	var lower error = &bankart.TransportError{Message: "connection reset"}
	fmt.Println(errors.Is(lower, bankart.ErrBankart), errors.Is(lower, payments.ErrPayment))

	var wrapped error = fmt.Errorf("charging: %w", &payments.ProviderError{Message: "timed out", OutcomeUnknown: true})
	fmt.Println(errors.Is(wrapped, payments.ErrPayment))
	// Output:
	// declined, tell the buyer (code 2003)
	// outcome unknown: ask, never repeat
	// rejected (code 1002): safe to correct and retry
	// unsupported: CANCEL_AT_PERIOD_END
	// not authenticated: signature-mismatch
	// not a payment failure
	// true false
	// true
}

// debitAndReport shows the Client below the SPI, where a declined card is an outcome and not an error.
func debitAndReport(ctx context.Context, client *bankart.Client) (string, error) {
	amount, err := payments.ParseDecimal("9.99")
	if err != nil {
		return "", err
	}
	request, err := bankart.NewPaymentRequestBuilder("order-2026-0003", amount, "EUR").
		RedirectURLs("https://shop.example/checkout/success",
			"https://shop.example/checkout/cancel",
			"https://shop.example/checkout/error",
			"https://shop.example/payments/bankart/callback").
		Build()
	if err != nil {
		return "", err
	}

	response, err := client.Debit(ctx, request)
	var api *bankart.APIError
	var transport *bankart.TransportError
	switch {
	case errors.As(err, &transport), errors.As(err, &api) && api.OutcomeUnknown:
		return "outcome unknown: look it up by merchant transaction id", nil
	case errors.As(err, &api):
		return fmt.Sprintf("rejected, HTTP %d, code %d", api.HTTPStatus, api.ErrorCode), nil
	case err != nil:
		return "", err
	case response.ReturnType == bankart.ReturnError:
		// A business outcome (a declined card, say), not a failed call. Branch on the codes in response.Errors.
		first := response.Errors[0]
		return fmt.Sprintf("declined with %d", first.ErrorCode), nil
	case !response.Success:
		return "outcome unknown: look it up by merchant transaction id", nil
	}
	return "started " + response.UUID, nil
}

func ExampleClient_Debit() {
	config, err := bankart.ProductionConfig("test-api-key", "my-api-user", "my-api-password", "test-shared-secret")
	if err != nil {
		fmt.Println(err)
		return
	}
	client, err := bankart.NewClient(config)
	if err != nil {
		fmt.Println(err)
		return
	}
	outcome, err := debitAndReport(context.Background(), client)
	fmt.Println(outcome, err)
}

func ExampleNotificationVerifier_VerifyAndParse() {
	// A fixed clock, so that the callback is inside the verifier's 60 second window whenever this runs.
	now := time.Date(2026, 7, 14, 13, 15, 3, 0, time.UTC)
	verifier, err := bankart.NewNotificationVerifierWith("test-shared-secret", signing.SHA512, bankart.DefaultMaxSkew, bankart.FixedClock(now))
	if err != nil {
		fmt.Println(err)
		return
	}

	// In production these five components, and the X-Signature value, come out of the request you received.
	// Here a Signer plays the gateway.
	body := []byte(`{"result":"OK","uuid":"7f3c91e2a4d05b8e6c15","merchantTransactionId":"order-2026-0001",` +
		`"transactionType":"DEBIT","amount":"9.99","currency":"EUR"}`)
	const contentType = "application/json; charset=utf-8"
	const requestURI = "/payments/bankart/callback?order=1"
	date := signing.FormatDate(now)
	gateway, _ := signing.NewSigner("test-shared-secret")
	presented := gateway.Sign("POST", body, contentType, date, requestURI)

	signed, err := signing.NewSignedRequest("POST", body, contentType, date, requestURI)
	if err != nil {
		fmt.Println(err)
		return
	}
	notification, err := verifier.VerifyAndParse(signed, presented)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(notification.TransactionType, notification.Result, notification.Amount, notification.Currency)

	// A callback that arrives too late (or too early) is refused before its signature is even compared.
	stale, _ := bankart.NewNotificationVerifierWith("test-shared-secret", signing.SHA512, bankart.DefaultMaxSkew,
		bankart.FixedClock(now.Add(5*time.Minute)))
	_, err = stale.VerifyAndParse(signed, presented)
	var rejected *bankart.SignatureError
	fmt.Println(errors.As(err, &rejected), errors.Is(err, bankart.ErrBankart))
	// Output:
	// DEBIT OK 9.99 EUR
	// true true
}

// signatureExampleBody is a synthetic compact body: the bytes sent are the bytes hashed, never a pretty-printed form.
const signatureExampleBody = `{"merchantTransactionId":"2026-03-14-0004","amount":"9.99","currency":"EUR"}`

func Example_signing() {
	signer, err := signing.NewSigner("test-shared-secret")
	if err != nil {
		fmt.Println(err)
		return
	}
	const contentType = "application/json; charset=utf-8"
	const date = "Tue, 14 Jul 2026 13:15:03 UTC"
	// The URI carries the substituted API key, not the literal {apiKey} the docs print.
	const requestURI = "/api/v3/transaction/test-api-key/debit"

	fmt.Println(signer.CanonicalMessage("POST", []byte(signatureExampleBody), contentType, date, requestURI))
	fmt.Println(signer.Sign("POST", []byte(signatureExampleBody), contentType, date, requestURI))
	// Output:
	// POST
	// 8241e01c5b80029b27075372cc42e1f54d076c721b63f47495a7b26100dc569b6dc0484e9cc84a0d4cf28d5a443892934dfb1b8c6de98249c6f032e701fc725e
	// application/json; charset=utf-8
	// Tue, 14 Jul 2026 13:15:03 UTC
	// /api/v3/transaction/test-api-key/debit
	// 371r15wpmtBTWoZ9M7R+IfeKf/SKY31zjHlq6iWDdcFWx9qy665zJVi6bJT3wgCrVGyr0YXjGFqzpftOCakkHw==
}

// provider is the README's copy of the payments.Provider interface. The two assignments below compile only while
// the copy and the real one have the same method set, so the README cannot drift from the code.
type provider interface {
	ID() string
	Capabilities() []payments.Capability
	StartCheckout(intent payments.PaymentIntent) (payments.RedirectTarget, error)
	HandleWebhook(webhook payments.InboundWebhook) (payments.Event, error)
	Reconcile(subscriptionRef string) (payments.SubscriptionSnapshot, error)
	CancelSubscription(subscriptionRef string, atPeriodEnd bool) (payments.SubscriptionSnapshot, error)
	Refund(request payments.RefundRequest) (payments.RefundReceipt, error)
}

var (
	_ provider          = payments.Provider(nil)
	_ payments.Provider = provider(nil)
)

// cancelOrHold cancels at the end of the paid period when the provider can, and otherwise reports that the
// consumer has to hold the cancellation itself.
func cancelOrHold(p payments.Provider, subscriptionRef string) (held bool, err error) {
	if payments.Supports(p, payments.CapabilityCancelAtPeriodEnd) {
		_, err = p.CancelSubscription(subscriptionRef, true)
		return false, err
	}
	// Keep the cancellation, and call CancelSubscription(ref, false) on the day the paid period ends.
	return true, nil
}

func Example_cancelAtPeriodEnd() {
	bank, err := newProvider()
	if err != nil {
		fmt.Println(err)
		return
	}
	held, err := cancelOrHold(bank, "SC-7d2f-41a0-9c6e-b815-03fa-5e27")
	fmt.Println(held, err)

	// Asking for it anyway is a refusal that names the capability, never an immediate cancellation.
	_, err = bank.CancelSubscription("SC-7d2f-41a0-9c6e-b815-03fa-5e27", true)
	fmt.Println(classify(err))
	// Output:
	// true <nil>
	// unsupported: CANCEL_AT_PERIOD_END
}
