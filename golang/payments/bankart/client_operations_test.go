package bankart_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
)

// One test per documented operation, asserting the request the docs describe and parsing their response.

func TestClientOperations(t *testing.T) {
	ctx := context.Background()

	t.Run("debit posts the documented body", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", clFinished)
		request := clMust(bankart.NewPaymentRequestBuilder("2026-03-14-0001", clAmount("9.99"), "EUR").
			RedirectURLs("https://example.com/success", "https://example.com/cancel",
				"https://example.com/error", "https://example.com/callback").
			Description("Example Product").
			MerchantMetaData("plan=basic").
			ExtraData(map[string]string{"orderRef": "A-1001"}).
			Customer(bankart.NewCustomerBuilder().FirstName("Ana").LastName("Petrova").Build()).
			ThreeDSecureData(bankart.NewThreeDSecureData(bankart.ThreeDSMandatory)).
			Language("en").
			Build())

		response, err := g.client(t).Debit(ctx, request)
		if err != nil {
			t.Fatalf("Debit: %v", err)
		}

		recorded := g.only(t)
		clAssertBasicAuth(t, recorded)
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("debit"))

		body := clJSON(t, recorded.Body)
		clWantText(t, body, "2026-03-14-0001", "merchantTransactionId")
		clWantText(t, body, "9.99", "amount") // clText fails unless the amount is a JSON string: amounts are strings on the wire
		clWantText(t, body, "EUR", "currency")
		clWantText(t, body, "https://example.com/success", "successUrl")
		clWantText(t, body, "https://example.com/cancel", "cancelUrl")
		clWantText(t, body, "https://example.com/error", "errorUrl")
		clWantText(t, body, "https://example.com/callback", "callbackUrl")
		clWantText(t, body, "Ana", "customer", "firstName")
		clWantText(t, body, "MANDATORY", "threeDSecureData", "3dsecure")
		clWantText(t, body, "A-1001", "extraData", "orderRef")
		clWantText(t, body, "Example Product", "description")
		clWantText(t, body, "plan=basic", "merchantMetaData")
		clWantText(t, body, "en", "language")

		if !response.Success || response.UUID != "7f3c91e2a4d05b8e6c15" ||
			response.PurchaseID != "20260321-7f3c91e2a4d05b8e6c15" || response.ReturnType != bankart.ReturnFinished ||
			response.PaymentMethod != "Creditcard" {
			t.Errorf("response = %+v", response)
		}
	})

	t.Run("a minimal debit is exactly the compact JSON that was signed", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", clFinished)

		if _, err := g.client(t).Debit(ctx, clAnyDebit(t)); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if want := `{"merchantTransactionId":"tx","amount":"9.99","currency":"EUR"}`; string(recorded.Body) != want {
			t.Errorf("body = %s, want %s", recorded.Body, want)
		}
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("debit"))
		if got := recorded.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
	})

	t.Run("a debit may not carry captureInMinutes, which only preauthorize accepts", func(t *testing.T) {
		g := clNewGateway(t)
		request := clMust(bankart.NewPaymentRequestBuilder("tx", clAmount("1.00"), "EUR").CaptureInMinutes("60").Build())

		_, err := g.client(t).Debit(ctx, request)

		if !errors.Is(err, payments.ErrInvalidArgument) || !strings.Contains(err.Error(), "captureInMinutes") {
			t.Fatalf("err = %v, want an invalid-argument error naming captureInMinutes", err)
		}
		g.noRequests(t)
	})

	t.Run("preauthorize accepts captureInMinutes", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("preauthorize", clFinished)
		request := clMust(bankart.NewPaymentRequestBuilder("2026-03-14-0002", clAmount("9.99"), "EUR").
			CaptureInMinutes("60").Build())

		if _, err := g.client(t).Preauthorize(ctx, request); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		clWantText(t, clJSON(t, recorded.Body), "60", "captureInMinutes")
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("preauthorize"))
	})

	t.Run("capture posts the reference and amount", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("capture", clFinished)
		request := clMust(bankart.NewCaptureRequest("2026-03-14-0003", "bcdef23456bcdef23456", clAmount("9.99"), "EUR"))

		if _, err := g.client(t).Capture(ctx, request); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		body := clJSON(t, recorded.Body)
		clWantText(t, body, "2026-03-14-0003", "merchantTransactionId")
		clWantText(t, body, "bcdef23456bcdef23456", "referenceUuid")
		clWantText(t, body, "9.99", "amount")
		clWantText(t, body, "EUR", "currency")
		if len(body) != 4 {
			t.Errorf("capture carries %d fields, want 4: %s", len(body), recorded.Body)
		}
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("capture"))
	})

	t.Run("a void carries only the reference, per the docs' example body", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("void", clFinished)
		request := clMust(bankart.NewVoidRequest("2026-03-14-0004", "bcdef23456bcdef23456"))

		if _, err := g.client(t).Void(ctx, request); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		body := clJSON(t, recorded.Body)
		clWantText(t, body, "2026-03-14-0004", "merchantTransactionId")
		clWantText(t, body, "bcdef23456bcdef23456", "referenceUuid")
		if clHas(body, "amount") || clHas(body, "currency") {
			t.Errorf("a full void carries an amount or a currency: %s", recorded.Body)
		}
		if want := `{"merchantTransactionId":"2026-03-14-0004","referenceUuid":"bcdef23456bcdef23456"}`; string(recorded.Body) != want {
			t.Errorf("body = %s, want %s", recorded.Body, want)
		}
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("void"))
	})

	t.Run("a partial void sends an amount", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("void", clFinished)
		amount := clAmount("4.00")

		_, err := g.client(t).Void(ctx, bankart.VoidRequest{
			MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: &amount, Currency: "EUR",
		})
		if err != nil {
			t.Fatal(err)
		}

		clWantText(t, clJSON(t, g.only(t).Body), "4.00", "amount")
	})

	t.Run("refund posts the documented body", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("refund", clFinished)

		_, err := g.client(t).Refund(ctx, bankart.RefundRequest{
			MerchantTransactionID: "2026-03-14-0007", ReferenceUUID: "bcdef23456bcdef23456",
			Amount: clAmount("9.99"), Currency: "EUR",
			CallbackURL: "https://example.com/callback", Description: "Refund money",
		})
		if err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if recorded.URI != g.transactionPath("refund") {
			t.Errorf("URI = %q", recorded.URI)
		}
		body := clJSON(t, recorded.Body)
		clWantText(t, body, "bcdef23456bcdef23456", "referenceUuid")
		clWantText(t, body, "https://example.com/callback", "callbackUrl")
		clWantText(t, body, "Refund money", "description")
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("refund"))
	})

	t.Run("a partial capture reports what is left in extraData.remainingAmount", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("capture", `{
		  "success": true,
		  "uuid": "7f3c91e2a4d05b8e6c15",
		  "purchaseId": "20260321-7f3c91e2a4d05b8e6c15",
		  "returnType": "FINISHED",
		  "paymentMethod": "Creditcard",
		  "extraData": { "remainingAmount": "5" }
		}`)
		request := clMust(bankart.NewCaptureRequest("tx", "ref", clAmount("4.99"), "EUR"))

		response, err := g.client(t).Capture(ctx, request)
		if err != nil {
			t.Fatal(err)
		}

		if remaining, ok := response.RemainingAmount(); !ok || remaining != "5" {
			t.Errorf("RemainingAmount = %q, %v", remaining, ok)
		}
	})

	t.Run("register stores an instrument", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("register", clFinished)
		request := clMust(bankart.NewRegisterRequestBuilder("2026-03-14-0005").
			Description("This is a register").
			Customer(bankart.NewCustomerBuilder().FirstName("Ana").LastName("Petrova").Build()).
			Build())

		if _, err := g.client(t).Register(ctx, request); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if recorded.URI != g.transactionPath("register") {
			t.Errorf("URI = %q", recorded.URI)
		}
		body := clJSON(t, recorded.Body)
		clWantText(t, body, "2026-03-14-0005", "merchantTransactionId")
		clWantText(t, body, "This is a register", "description")
		if clHas(body, "amount") {
			t.Errorf("a register never carries an amount: %s", recorded.Body)
		}
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("register"))
	})

	t.Run("deregister removes a stored instrument", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("deregister", clFinished)

		_, err := g.client(t).Deregister(ctx, bankart.DeregisterRequest{
			MerchantTransactionID: "2026-03-14-0006", ReferenceUUID: "bcdef23456bcdef23456",
			TokenType: bankart.TokenAll, MerchantMetaData: "plan=basic",
		})
		if err != nil {
			t.Fatal(err)
		}

		body := clJSON(t, g.only(t).Body)
		clWantText(t, body, "bcdef23456bcdef23456", "referenceUuid")
		clWantText(t, body, "ALL", "tokenType")
		clWantText(t, body, "plan=basic", "merchantMetaData")
	})

	t.Run("payout credits the customer", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("payout", clFinished)
		request := clMust(bankart.NewPayoutRequestToReference("2026-03-14-0011", "bcdef23456bcdef23456", clAmount("9.99"), "EUR"))

		if _, err := g.client(t).Payout(ctx, request); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if recorded.URI != g.transactionPath("payout") {
			t.Errorf("URI = %q", recorded.URI)
		}
		clWantText(t, clJSON(t, recorded.Body), "bcdef23456bcdef23456", "referenceUuid")
	})

	t.Run("a recurring charge references the initial transaction's uuid", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", clFinished)
		request := clMust(bankart.NewPaymentRequestBuilder("2026-03-14-0009", clAmount("9.99"), "EUR").
			ReferenceUUID("7f3c91e2a4d05b8e6c15").
			TransactionIndicator(bankart.IndicatorRecurring).
			Build())

		if _, err := g.client(t).Debit(ctx, request); err != nil {
			t.Fatal(err)
		}

		body := clJSON(t, g.only(t).Body)
		clWantText(t, body, "7f3c91e2a4d05b8e6c15", "referenceUuid")
		clWantText(t, body, "RECURRING", "transactionIndicator")
	})

	t.Run("a payment.js token is sent as transactionToken", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", clFinished)
		request := clMust(bankart.NewPaymentRequestBuilder("tx", clAmount("9.99"), "EUR").
			TransactionToken("ix::tRaNsAcT1OnToK3N").Build())

		if _, err := g.client(t).Debit(ctx, request); err != nil {
			t.Fatal(err)
		}

		clWantText(t, clJSON(t, g.only(t).Body), "ix::tRaNsAcT1OnToK3N", "transactionToken")
	})

	t.Run("without a shared secret no signature headers are sent at all", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", clFinished)

		if _, err := g.unsignedClient(t).Debit(ctx, clAnyDebit(t)); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		for _, header := range []string{"X-Signature", "X-Date", "Date"} {
			if values := recorded.Header.Values(header); len(values) != 0 {
				t.Errorf("an unsigned request carries %s = %v", header, values)
			}
		}
		clAssertBasicAuth(t, recorded)
		if got := recorded.Header.Get("Content-Type"); got != clContentType {
			t.Errorf("Content-Type = %q", got)
		}
	})

	t.Run("the response's returnData is read for whichever shape arrives", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{
		  "success": true,
		  "uuid": "7f3c91e2a4d05b8e6c15",
		  "purchaseId": "20260321-7f3c91e2a4d05b8e6c15",
		  "returnType": "FINISHED",
		  "paymentMethod": "Creditcard",
		  "returnData": {
		    "_TYPE": "cardData",
		    "type": "visa",
		    "lastFourDigits": "1111",
		    "binBrand": "VISA",
		    "fingerprint": "Qm4tR8xLw2Zp6Vd1"
		  }
		}`)

		response, err := g.client(t).Debit(ctx, clAnyDebit(t))
		if err != nil {
			t.Fatal(err)
		}

		card, ok := response.CardData()
		if !ok {
			t.Fatalf("no card data in %+v", response)
		}
		if card.LastFourDigits != "1111" || card.Fingerprint != "Qm4tR8xLw2Zp6Vd1" {
			t.Errorf("card = %+v", card)
		}
	})

	t.Run("every transaction operation posts to its own path", func(t *testing.T) {
		g := clNewGateway(t)
		client := g.client(t)
		debit := clAnyDebit(t)
		capture := clMust(bankart.NewCaptureRequest("tx", "ref", clAmount("1.00"), "EUR"))
		void := clMust(bankart.NewVoidRequest("tx", "ref"))
		refund := clMust(bankart.NewRefundRequest("tx", "ref", clAmount("1.00"), "EUR"))
		register := clMust(bankart.NewRegisterRequestBuilder("tx").Build())
		deregister := clMust(bankart.NewDeregisterRequest("tx", "ref"))
		payout := clMust(bankart.NewPayoutRequestToReference("tx", "ref", clAmount("1.00"), "EUR"))
		incremental := clMust(bankart.NewIncrementalAuthorizationRequest("tx", "ref", clAmount("1.00"), "EUR"))
		calls := map[string]func() (bankart.TransactionResponse, error){
			"debit":                    func() (bankart.TransactionResponse, error) { return client.Debit(ctx, debit) },
			"preauthorize":             func() (bankart.TransactionResponse, error) { return client.Preauthorize(ctx, debit) },
			"capture":                  func() (bankart.TransactionResponse, error) { return client.Capture(ctx, capture) },
			"void":                     func() (bankart.TransactionResponse, error) { return client.Void(ctx, void) },
			"refund":                   func() (bankart.TransactionResponse, error) { return client.Refund(ctx, refund) },
			"register":                 func() (bankart.TransactionResponse, error) { return client.Register(ctx, register) },
			"deregister":               func() (bankart.TransactionResponse, error) { return client.Deregister(ctx, deregister) },
			"payout":                   func() (bankart.TransactionResponse, error) { return client.Payout(ctx, payout) },
			"incrementalAuthorization": func() (bankart.TransactionResponse, error) { return client.IncrementalAuthorization(ctx, incremental) },
		}
		for operation, call := range calls {
			g.stubTransaction(operation, clFinished)
			g.reset()

			if _, err := call(); err != nil {
				t.Errorf("%s: %v", operation, err)
				continue
			}

			clAssertSignature(t, g.only(t), http.MethodPost, g.transactionPath(operation))
		}
	})

	t.Run("the default client signs with the real clock", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", clFinished)
		client, err := bankart.NewClient(g.signingConfig(t))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := client.Debit(ctx, clAnyDebit(t)); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		date := recorded.Header.Get("X-Date")
		sent, ok := bankart.ParseHeaderDate(date)
		if !ok {
			t.Fatalf("X-Date %q does not parse", date)
		}
		if skew := bankart.SystemClock.Now().Sub(sent); skew < -5*time.Second || skew > 5*time.Second {
			t.Errorf("X-Date %q is %v from now", date, skew)
		}
		if recorded.Header.Get("Date") != date || recorded.Header.Get("X-Signature") == "" {
			t.Errorf("headers = %v", recorded.Header)
		}
	})
}
