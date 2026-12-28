package bankart_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

// The whole hosted-checkout round trip, end to end: start the payment, take the redirect, then receive, verify and
// acknowledge the notification that actually decides it.
//
// Written as one narrative because the pieces only make sense together: in particular that the order is settled by
// the callback and not by the synchronous response, and that the same notification will arrive again if the
// acknowledgement is not exactly HTTP 200 "OK".

const clCheckoutCallbackURI = "/payments/bankart/callback"

const clRedirectResponse = `{
  "success": true,
  "uuid": "7f3c91e2a4d05b8e6c15",
  "purchaseId": "20260321-7f3c91e2a4d05b8e6c15",
  "returnType": "REDIRECT",
  "redirectType": "iframe",
  "redirectUrl": "https://gateway.bankart.si/payment/form/7f3c91e2a4",
  "paymentMethod": "Creditcard"
}`

// clOrders stands in for the merchant's order table.
type clOrders struct {
	mu     sync.Mutex
	states map[string]string
}

func clNewOrders() *clOrders { return &clOrders{states: map[string]string{}} }

func (o *clOrders) put(uuid, state string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.states[uuid] = state
}

func (o *clOrders) get(uuid string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.states[uuid]
}

func (o *clOrders) size() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.states)
}

// clMerchant is a merchant's callback endpoint: verify, act, and only then answer "OK". Returning the
// acknowledgement before the state is durable would turn a crash into a lost payment, since the gateway takes
// 200/OK as the end of its retry schedule.
type clMerchant struct {
	t        *testing.T
	orders   *clOrders
	verifier *bankart.NotificationVerifier
}

func clNewMerchant(t *testing.T, orders *clOrders) *clMerchant {
	t.Helper()
	verifier, err := bankart.NewNotificationVerifierWith(clSecret, signing.SHA512, bankart.DefaultMaxSkew, bankart.FixedClock(clWireNow))
	if err != nil {
		t.Fatal(err)
	}
	return &clMerchant{t: t, orders: orders, verifier: verifier}
}

func (m *clMerchant) receive(body, signature string) (string, error) {
	request, err := signing.PostRequest(body, clContentType, signing.FormatDate(clWireNow), clCheckoutCallbackURI)
	if err != nil {
		return "", err
	}
	notification, err := m.verifier.VerifyAndParse(request, signature)
	if err != nil {
		return "", err
	}
	if notification.IsSuccess() {
		m.orders.put(notification.UUID, "PAID")
	} else {
		m.orders.put(notification.UUID, "FAILED")
	}
	return bankart.NotificationAcknowledgement, nil
}

func (m *clMerchant) sign(body string) string {
	request, err := signing.PostRequest(body, clContentType, signing.FormatDate(clWireNow), clCheckoutCallbackURI)
	if err != nil {
		m.t.Fatal(err)
	}
	return clSignWith(m.t, clSecret, signing.SHA512, request)
}

func clNotificationFor(uuid, merchantTransactionID string) string {
	return fmt.Sprintf(`{
  "result": "OK",
  "uuid": %q,
  "merchantTransactionId": %q,
  "purchaseId": "20260321-7f3c91e2a4d05b8e6c15",
  "transactionType": "DEBIT",
  "paymentMethod": "Creditcard",
  "amount": "9.99",
  "currency": "EUR"
}`, uuid, merchantTransactionID)
}

func TestCheckoutFlow(t *testing.T) {
	ctx := context.Background()

	t.Run("start a checkout, then settle it on the notification", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", clRedirectResponse)
		orders := clNewOrders()
		merchant := clNewMerchant(t, orders)
		request := clMust(bankart.NewPaymentRequestBuilder("2026-03-14-0007", clAmount("9.99"), "EUR").
			RedirectURLs("https://shop.example/success", "https://shop.example/cancel",
				"https://shop.example/error", "https://shop.example"+clCheckoutCallbackURI).
			Customer(bankart.NewCustomerBuilder().FirstName("Ana").LastName("Petrova").Build()).
			Description("Example Product").
			Build())

		redirect, err := g.client(t).StartCheckout(ctx, request)
		if err != nil {
			t.Fatalf("StartCheckout: %v", err)
		}

		if redirect.RedirectURL != "https://gateway.bankart.si/payment/form/7f3c91e2a4" {
			t.Errorf("RedirectURL = %q", redirect.RedirectURL)
		}
		if redirect.RedirectType != bankart.RedirectIframe || !redirect.IsIframe() {
			t.Errorf("RedirectType = %q", redirect.RedirectType)
		}
		if redirect.UUID != "7f3c91e2a4d05b8e6c15" || redirect.PurchaseID != "20260321-7f3c91e2a4d05b8e6c15" ||
			redirect.PaymentMethod != "Creditcard" {
			t.Errorf("redirect = %+v", redirect)
		}
		recorded := g.only(t)
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("debit"))
		clWantText(t, clJSON(t, recorded.Body), "https://shop.example"+clCheckoutCallbackURI, "callbackUrl")

		// What a merchant must do before sending the customer anywhere: the notification can arrive before the
		// browser comes back, and it will name this uuid.
		orders.put(redirect.UUID, "AWAITING_PAYMENT")

		body := clNotificationFor(redirect.UUID, "2026-03-14-0007")
		acknowledgement, err := merchant.receive(body, merchant.sign(body))
		if err != nil {
			t.Fatalf("receive: %v", err)
		}

		if acknowledgement != "OK" || bankart.NotificationAcknowledgement != "OK" {
			t.Errorf("acknowledgement = %q", acknowledgement)
		}
		if got := orders.get(redirect.UUID); got != "PAID" {
			t.Errorf("order = %q, want PAID", got)
		}
	})

	t.Run("a repeated notification is safe, which it has to be: the gateway retries", func(t *testing.T) {
		orders := clNewOrders()
		merchant := clNewMerchant(t, orders)
		body := clNotificationFor("uuid-1", "tx-1")
		orders.put("uuid-1", "AWAITING_PAYMENT")

		for range 2 {
			if _, err := merchant.receive(body, merchant.sign(body)); err != nil {
				t.Fatal(err)
			}
		}

		if got := orders.get("uuid-1"); got != "PAID" {
			t.Errorf("order = %q", got)
		}
		if orders.size() != 1 {
			t.Errorf("%d orders, want 1", orders.size())
		}
	})

	t.Run("a failed transaction may later succeed, and the later word wins", func(t *testing.T) {
		orders := clNewOrders()
		merchant := clNewMerchant(t, orders)
		orders.put("uuid-2", "AWAITING_PAYMENT")
		failure := `{"result":"ERROR","uuid":"uuid-2","merchantTransactionId":"tx-2","code":"2003",
 "message":"Transaction declined"}`
		success := clNotificationFor("uuid-2", "tx-2")

		if _, err := merchant.receive(failure, merchant.sign(failure)); err != nil {
			t.Fatal(err)
		}
		if got := orders.get("uuid-2"); got != "FAILED" {
			t.Errorf("after the failure: order = %q", got)
		}

		if _, err := merchant.receive(success, merchant.sign(success)); err != nil {
			t.Fatal(err)
		}
		if got := orders.get("uuid-2"); got != "PAID" {
			t.Errorf("after the success: order = %q", got)
		}
	})

	t.Run("an unsigned or forged callback never reaches the order", func(t *testing.T) {
		orders := clNewOrders()
		merchant := clNewMerchant(t, orders)
		orders.put("uuid-3", "AWAITING_PAYMENT")
		body := clNotificationFor("uuid-3", "tx-3")
		request, err := signing.PostRequest(body, clContentType, signing.FormatDate(clWireNow), clCheckoutCallbackURI)
		if err != nil {
			t.Fatal(err)
		}
		forged := clSignWith(t, "attacker-secret", signing.SHA512, request)

		for name, signature := range map[string]string{"forged": forged, "unsigned": ""} {
			_, err := merchant.receive(body, signature)

			var signatureError *bankart.SignatureError
			if !errors.As(err, &signatureError) {
				t.Errorf("%s: err = %v (%T), want *bankart.SignatureError", name, err, err)
			}
		}

		if got := orders.get("uuid-3"); got != "AWAITING_PAYMENT" {
			t.Errorf("order = %q, want it untouched", got)
		}
	})

	t.Run("the merchant's HTTP endpoint answers 200 OK only to an authentic notification", func(t *testing.T) {
		orders := clNewOrders()
		merchant := clNewMerchant(t, orders)
		orders.put("uuid-4", "AWAITING_PAYMENT")
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			received, _ := io.ReadAll(r.Body)
			request, err := signing.NewSignedRequest(r.Method, received, r.Header.Get("Content-Type"), r.Header.Get("Date"), r.RequestURI)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			notification, err := merchant.verifier.VerifyAndParse(request, r.Header.Get(bankart.SignatureHeader))
			var signatureError *bankart.SignatureError
			var parseError *bankart.NotificationError
			switch {
			case errors.As(err, &signatureError):
				http.Error(w, "unauthorised", http.StatusUnauthorized)
			case errors.As(err, &parseError):
				http.Error(w, "unreadable", http.StatusBadRequest)
			default:
				orders.put(notification.UUID, "PAID")
				_, _ = w.Write([]byte(bankart.NotificationAcknowledgement))
			}
		})
		body := clNotificationFor("uuid-4", "tx-4")
		send := func(body, signature string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodPost, clCheckoutCallbackURI, strings.NewReader(body))
			r.Header.Set("Content-Type", clContentType)
			r.Header.Set("Date", signing.FormatDate(clWireNow))
			if signature != "" {
				r.Header.Set(bankart.SignatureHeader, signature)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			return w
		}

		if w := send(body, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("unsigned: status %d", w.Code)
		}
		if got := orders.get("uuid-4"); got != "AWAITING_PAYMENT" {
			t.Errorf("after the unsigned attempt: order = %q", got)
		}
		w := send(body, merchant.sign(body))
		if w.Code != http.StatusOK || w.Body.String() != "OK" {
			t.Errorf("signed: status %d body %q", w.Code, w.Body.String())
		}
		if got := orders.get("uuid-4"); got != "PAID" {
			t.Errorf("after the signed attempt: order = %q", got)
		}
		garbage := "not json"
		if w := send(garbage, merchant.sign(garbage)); w.Code != http.StatusBadRequest {
			t.Errorf("authentic but unreadable: status %d", w.Code)
		}
	})

	t.Run("a declined checkout is raised with the gateway's reason", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{
		  "success": false,
		  "uuid": "7f3c91e2a4d05b8e6c15",
		  "returnType": "ERROR",
		  "errors": [{"errorMessage": "Stolen card", "errorCode": 2016,
		              "adapterMessage": "declined", "adapterCode": "05"}]
		}`)

		_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))

		var failed *bankart.TransactionFailedError
		if !errors.As(err, &failed) {
			t.Fatalf("err = %v (%T), want *bankart.TransactionFailedError", err, err)
		}
		if first, ok := failed.FirstError(); !ok || first.ErrorCode != 2016 {
			t.Errorf("FirstError = %+v, %v", first, ok)
		}
		if failed.UUID() != "7f3c91e2a4d05b8e6c15" {
			t.Errorf("UUID = %q", failed.UUID())
		}
		if !errors.Is(err, bankart.ErrBankart) {
			t.Error("does not match ErrBankart")
		}
	})

	t.Run("a connector that answers FINISHED instead of REDIRECT is a configuration problem, and says so", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success": true, "uuid": "u", "returnType": "FINISHED", "paymentMethod": "Creditcard"}`)

		_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))

		clWantPlainError(t, err, "Expected a REDIRECT", "FINISHED")
	})

	t.Run("a FINISHED answer without success is no decline: the buyer may have been charged", func(t *testing.T) {
		for _, body := range []string{
			`{"uuid": "u", "returnType": "FINISHED"}`, `{"success": false, "uuid": "u", "returnType": "FINISHED"}`,
		} {
			g := clNewGateway(t)
			g.stubTransaction("debit", body)
			g.stubTransaction("register", body)

			_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))
			clWantPlainError(t, err, "Expected a REDIRECT", "FINISHED")

			_, err = g.client(t).StartRegistration(ctx, clMust(bankart.NewRegisterRequestBuilder("tx").Build()))
			clWantPlainError(t, err, "Expected a REDIRECT", "FINISHED")
		}
	})

	t.Run("a pending answer is not a redirect either", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success": true, "uuid": "u", "returnType": "PENDING"}`)

		_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))

		clWantPlainError(t, err, "Expected a REDIRECT", "PENDING")
	})

	t.Run("a redirect without a URL is rejected", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success": true, "uuid": "u", "returnType": "REDIRECT", "paymentMethod": "Creditcard"}`)

		_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))

		clWantPlainError(t, err, "Expected a REDIRECT", "REDIRECT")
	})

	t.Run("a redirect with a blank URL is rejected", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success": true, "uuid": "u", "returnType": "REDIRECT", "redirectUrl": "   "}`)

		_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))

		clWantPlainError(t, err, "Expected a REDIRECT", "REDIRECT")
	})

	t.Run("a REDIRECT that the gateway did not mark successful is neither a redirect nor a decline", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success": false, "uuid": "u", "returnType": "REDIRECT", "redirectUrl": "https://gateway.bankart.si/x"}`)

		_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))

		clWantPlainError(t, err, "Expected a REDIRECT", "success false")
	})

	t.Run("a checkout the gateway refused outright is the gateway's error, not a missing redirect", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success": false, "errorMessage": "Signature invalid", "errorCode": 1004}`)

		_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))

		if apiError := clAPIError(t, err); apiError.ErrorCode != 1004 {
			t.Errorf("ErrorCode = %d", apiError.ErrorCode)
		}
	})

	t.Run("a checkout that never reached the gateway is a transport failure", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Reset: true})

		_, err := g.client(t).StartCheckout(ctx, clAnyDebit(t))

		clTransportError(t, err)
	})

	t.Run("an invalid checkout request is refused before anything is sent", func(t *testing.T) {
		g := clNewGateway(t)

		_, err := g.client(t).StartCheckout(ctx, bankart.PaymentRequest{})

		if err == nil {
			t.Fatal("StartCheckout accepted an empty request")
		}
		g.noRequests(t)
	})

	t.Run("registering a card through the hosted page redirects the same way", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("register", clRedirectResponse)
		request := clMust(bankart.NewRegisterRequestBuilder("2026-03-14-0005").
			RedirectURLs("https://shop.example/success", "https://shop.example/cancel",
				"https://shop.example/error", "https://shop.example"+clCheckoutCallbackURI).
			Build())

		redirect, err := g.client(t).StartRegistration(ctx, request)
		if err != nil {
			t.Fatalf("StartRegistration: %v", err)
		}

		if redirect.UUID != "7f3c91e2a4d05b8e6c15" || !strings.Contains(redirect.RedirectURL, "gateway.bankart.si") {
			t.Errorf("redirect = %+v", redirect)
		}
		clAssertSignature(t, g.only(t), http.MethodPost, g.transactionPath("register"))
	})

	t.Run("a declined registration is raised", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("register", `{"success": false, "uuid": "u", "returnType": "ERROR", "errors": []}`)

		_, err := g.client(t).StartRegistration(ctx, clMust(bankart.NewRegisterRequestBuilder("tx").Build()))

		var failed *bankart.TransactionFailedError
		if !errors.As(err, &failed) {
			t.Fatalf("err = %v (%T), want *bankart.TransactionFailedError", err, err)
		}
		if _, ok := failed.FirstError(); ok {
			t.Error("FirstError reports an error the gateway did not send")
		}
	})

	t.Run("a registration answered with FINISHED is a configuration problem", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("register", clFinished)

		_, err := g.client(t).StartRegistration(ctx, clMust(bankart.NewRegisterRequestBuilder("tx").Build()))

		clWantPlainError(t, err, "Expected a REDIRECT", "FINISHED")
	})

	t.Run("a stale callback is refused even when correctly signed", func(t *testing.T) {
		orders := clNewOrders()
		merchant := clNewMerchant(t, orders)
		orders.put("uuid-5", "AWAITING_PAYMENT")
		body := clNotificationFor("uuid-5", "tx-5")
		stale := signing.FormatDate(clWireNow.Add(-10 * time.Minute))
		request, err := signing.PostRequest(body, clContentType, stale, clCheckoutCallbackURI)
		if err != nil {
			t.Fatal(err)
		}

		_, err = merchant.verifier.VerifyAndParse(request, clSignWith(t, clSecret, signing.SHA512, request))

		var signatureError *bankart.SignatureError
		if !errors.As(err, &signatureError) {
			t.Fatalf("err = %v, want *bankart.SignatureError", err)
		}
		if got := orders.get("uuid-5"); got != "AWAITING_PAYMENT" {
			t.Errorf("order = %q", got)
		}
	})
}

// clWantPlainError checks for the library's own *bankart.Error (neither a gateway verdict nor a transport failure)
// whose message names every part.
func clWantPlainError(t *testing.T, err error, parts ...string) {
	t.Helper()
	var plain *bankart.Error
	if !errors.As(err, &plain) {
		t.Fatalf("err = %v (%T), want *bankart.Error", err, err)
	}
	if !errors.Is(err, bankart.ErrBankart) {
		t.Errorf("%v does not match ErrBankart", err)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("message %q does not contain %q", err.Error(), part)
		}
	}
	var failed *bankart.TransactionFailedError
	if errors.As(err, &failed) {
		t.Errorf("%v is also a TransactionFailedError", err)
	}
}
