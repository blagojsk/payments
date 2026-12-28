package bankart_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/internal/fixtures"
	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
)

// The line this file holds is that a declined card and a broken integration are different events. Conflating them is
// how a payments client ends up retrying something it should have surfaced, or surfacing something it should have
// retried.

func clAPIError(t *testing.T, err error) *bankart.APIError {
	t.Helper()
	var apiError *bankart.APIError
	if !errors.As(err, &apiError) {
		t.Fatalf("err = %v (%T), want *bankart.APIError", err, err)
	}
	if !errors.Is(err, bankart.ErrBankart) {
		t.Errorf("%v does not match ErrBankart", err)
	}
	return apiError
}

func clTransportError(t *testing.T, err error) *bankart.TransportError {
	t.Helper()
	var transport *bankart.TransportError
	if !errors.As(err, &transport) {
		t.Fatalf("err = %v (%T), want *bankart.TransportError", err, err)
	}
	if !errors.Is(err, bankart.ErrBankart) {
		t.Errorf("%v does not match ErrBankart", err)
	}
	var apiError *bankart.APIError
	if errors.As(err, &apiError) {
		t.Errorf("a transport failure is also an APIError: %v", err)
	}
	return transport
}

func TestClientErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("a declined transaction is returned, not raised", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{
		  "success": false,
		  "uuid": "7f3c91e2a4d05b8e6c15",
		  "purchaseId": "20260321-7f3c91e2a4d05b8e6c15",
		  "returnType": "ERROR",
		  "paymentMethod": "Creditcard",
		  "errors": [
		    {
		      "errorMessage": "Request failed",
		      "errorCode": 1000,
		      "adapterMessage": "Invalid parameters given",
		      "adapterCode": "1234"
		    }
		  ]
		}`)

		response, err := g.client(t).Debit(ctx, clAnyDebit(t))

		if err != nil {
			t.Fatalf("Debit: %v", err)
		}
		if !response.IsError() || response.ReturnType != bankart.ReturnError {
			t.Errorf("response = %+v", response)
		}
		want := bankart.TransactionError{
			ErrorMessage: "Request failed", ErrorCode: 1000, AdapterMessage: "Invalid parameters given", AdapterCode: "1234",
		}
		if len(response.Errors) != 1 || response.Errors[0] != want {
			t.Errorf("Errors = %+v, want [%+v]", response.Errors, want)
		}
	})

	t.Run("a rejected signature is raised, because no retry will fix it", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{
		  "success": false,
		  "errorMessage": "Signature invalid",
		  "errorCode": 1004
		}`)

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		apiError := clAPIError(t, err)
		if apiError.ErrorCode != 1004 {
			t.Errorf("ErrorCode = %d", apiError.ErrorCode)
		}
		if apiError.Message != "Signature invalid" || err.Error() != "Signature invalid" {
			t.Errorf("Message = %q, Error() = %q", apiError.Message, err.Error())
		}
		if !strings.Contains(apiError.RawBody, "1004") {
			t.Errorf("RawBody = %q", apiError.RawBody)
		}
	})

	t.Run("reports rate limiting by code", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success": false, "errorMessage": "Too many requests", "errorCode": 1009}`)

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		if apiError := clAPIError(t, err); apiError.ErrorCode != 1009 {
			t.Errorf("ErrorCode = %d", apiError.ErrorCode)
		}
	})

	t.Run("a general error carries the HTTP status it arrived under, not an assumed 200", func(t *testing.T) {
		// The body is the OpenAPI spec's own "general error, e.g. validation" example. The spec gives no status
		// for it, which is exactly why the status is passed through rather than assumed.
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{
			Status: 400, Body: `{"success": false, "errorMessage": "root: 'amount' is required", "errorCode": 1002}`,
		})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		apiError := clAPIError(t, err)
		if apiError.HTTPStatus != 400 || apiError.ErrorCode != 1002 {
			t.Errorf("HTTPStatus = %d, ErrorCode = %d", apiError.HTTPStatus, apiError.ErrorCode)
		}
	})

	t.Run("a rejected credential is a 401 and keeps its code", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{
			Status: 401, Body: `{"success": false, "errorMessage": "Unauthorized", "errorCode": 1001}`,
		})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		apiError := clAPIError(t, err)
		if apiError.HTTPStatus != 401 || apiError.ErrorCode != 1001 || apiError.Message != "Unauthorized" {
			t.Errorf("error = %+v", apiError)
		}
	})

	t.Run("a rate-limited status lookup reports 429, so a poller can tell it from a rejection", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodGet, g.statusPath("getByMerchantTransactionId", "order-1"), clScripted{
			Status: 429, Body: `{"success": false, "errorMessage": "Too many requests", "errorCode": 1009}`,
		})

		_, err := g.client(t).StatusByMerchantTransactionID(ctx, "order-1")

		apiError := clAPIError(t, err)
		if apiError.HTTPStatus != 429 || apiError.ErrorCode != 1009 {
			t.Errorf("HTTPStatus = %d, ErrorCode = %d", apiError.HTTPStatus, apiError.ErrorCode)
		}
	})

	t.Run("a general error under 200 still reports 200", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success": false, "errorMessage": "Signature invalid", "errorCode": 1004}`)

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		if apiError := clAPIError(t, err); apiError.HTTPStatus != 200 {
			t.Errorf("HTTPStatus = %d", apiError.HTTPStatus)
		}
	})

	t.Run("an unreadable response shape keeps its HTTP status", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{
			Status: 503, Body: `{"returnType":"FINISHED","errors":"not-an-array"}`,
		})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		if apiError := clAPIError(t, err); apiError.HTTPStatus != 503 {
			t.Errorf("HTTPStatus = %d", apiError.HTTPStatus)
		}
	})

	t.Run("rejects a non-JSON body", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Status: 502, Body: "<html>Bad Gateway</html>"})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		apiError := clAPIError(t, err)
		if apiError.HTTPStatus != 502 || apiError.RawBody != "<html>Bad Gateway</html>" {
			t.Errorf("error = %+v", apiError)
		}
		if !strings.Contains(apiError.Message, "unparseable") || !strings.Contains(apiError.Message, "502") {
			t.Errorf("Message = %q", apiError.Message)
		}
	})

	t.Run("a rejected credential with a plain-text body is still an API error with its status", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Status: 401, Body: "Unauthorized"})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		if apiError := clAPIError(t, err); apiError.HTTPStatus != 401 {
			t.Errorf("HTTPStatus = %d", apiError.HTTPStatus)
		}
	})

	t.Run("rejects a JSON body that is not an object", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Status: 200, Body: "[]"})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		apiError := clAPIError(t, err)
		if !strings.Contains(apiError.Message, "non-JSON body") {
			t.Errorf("Message = %q", apiError.Message)
		}
	})

	t.Run("rejects an empty body", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Status: 200, Body: ""})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		apiError := clAPIError(t, err)
		if !strings.Contains(apiError.Message, "non-JSON body") || apiError.HTTPStatus != 200 {
			t.Errorf("error = %+v", apiError)
		}
	})

	t.Run("rejects a whitespace-only body", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Status: 200, Body: " \n\t "})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		clAPIError(t, err)
	})

	t.Run("a response whose fields cannot be read is an API error, not a silent zero", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"returnType":"FINISHED","errors":"not-an-array"}`)

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		apiError := clAPIError(t, err)
		if !strings.Contains(apiError.Message, "Could not read") {
			t.Errorf("Message = %q", apiError.Message)
		}
		if !strings.Contains(apiError.RawBody, "not-an-array") {
			t.Errorf("RawBody = %q", apiError.RawBody)
		}
	})

	t.Run("the general-error shape is read leniently so the refusal's own code survives", func(t *testing.T) {
		cases := []struct {
			name, body string
			code       int
			message    string
		}{
			{"a code sent as text", `{"success":false,"errorMessage":"m","errorCode":"1004"}`, 1004, "m"},
			{"a code sent as a decimal", `{"success":false,"errorMessage":"m","errorCode":1004.0}`, 1004, "m"},
			{"a code that is not a number", `{"success":false,"errorMessage":"m","errorCode":"abc"}`, 0, "m"},
			{"a code too large for an int", `{"success":false,"errorMessage":"m","errorCode":99999999999999999999}`, 0, "m"},
			{"a code that is a list", `{"success":false,"errorMessage":"m","errorCode":[1004]}`, 0, "m"},
			{"a message that is not text", `{"success":false,"errorMessage":42,"errorCode":1004}`, 1004, "Gateway rejected the request"},
			{"no message", `{"success":false,"errorCode":1004}`, 1004, "Gateway rejected the request"},
			{"no success flag", `{"errorMessage":"m","errorCode":1004}`, 1004, "m"},
			{"success sent as text", `{"success":"false","errorMessage":"m","errorCode":1004}`, 1004, "m"},
			{"a null code is no code at all, so not a general error", `{"returnType":"ERROR","errorCode":null,"success":false}`, -1, ""},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				g := clNewGateway(t)
				g.stubTransaction("debit", c.body)

				response, err := g.client(t).Debit(ctx, clAnyDebit(t))

				if c.code < 0 {
					if err != nil || !response.IsError() {
						t.Fatalf("response = %+v, err = %v; want a returned failed transaction", response, err)
					}
					return
				}
				apiError := clAPIError(t, err)
				if apiError.ErrorCode != c.code || apiError.Message != c.message {
					t.Errorf("ErrorCode = %d, Message = %q; want %d, %q", apiError.ErrorCode, apiError.Message, c.code, c.message)
				}
			})
		}
	})

	t.Run("a body with a returnType is never a general error, whatever else it carries", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success":false,"uuid":"u","returnType":"ERROR","errorMessage":"m","errorCode":1004}`)

		response, err := g.client(t).Debit(ctx, clAnyDebit(t))

		if err != nil {
			t.Fatalf("Debit: %v", err)
		}
		if response.UUID != "u" || !response.IsError() {
			t.Errorf("response = %+v", response)
		}
	})

	t.Run("a successful body that happens to carry an errorCode is not an error", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success":true,"uuid":"u","errorCode":0}`)

		response, err := g.client(t).Debit(ctx, clAnyDebit(t))

		if err != nil || !response.Success {
			t.Fatalf("response = %+v, err = %v", response, err)
		}
	})

	t.Run("a dropped connection is a transport failure: the outcome is unknown, not failed", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Reset: true})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		transport := clTransportError(t, err)
		if !strings.Contains(transport.Message, "failed") || !strings.Contains(transport.Message, g.transactionPath("debit")) {
			t.Errorf("Message = %q", transport.Message)
		}
		if transport.Cause == nil || errors.Unwrap(err) == nil {
			t.Error("the transport failure lost its cause")
		}
	})

	t.Run("a response cut off mid-body is a transport failure too", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Truncate: true})

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		transport := clTransportError(t, err)
		if transport.Cause == nil {
			t.Error("the transport failure lost its cause")
		}
	})

	t.Run("timeouts are transport failures", func(t *testing.T) {
		// The delay is kept short and the client's deadline far shorter, rather than the reverse: a long in-flight
		// response outlives the test.
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Status: 200, Body: "{}", Delay: 600 * time.Millisecond})
		config, err := g.signingConfig(t).WithTimeout(50 * time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		impatient := clBuild(t, config)

		_, err = impatient.Debit(ctx, clAnyDebit(t))

		clTransportError(t, err)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want it to wrap context.DeadlineExceeded", err)
		}
	})

	t.Run("a caller's context that is already cancelled never sends", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", clFinished)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		_, err := g.client(t).Debit(cancelled, clAnyDebit(t))

		clTransportError(t, err)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want it to wrap context.Canceled", err)
		}
		g.noRequests(t)
	})

	t.Run("cancelling while the gateway is thinking is a transport failure", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Status: 200, Body: "{}", Delay: 10 * time.Second})
		cancellable, cancel := context.WithCancel(ctx)
		defer cancel()
		time.AfterFunc(50*time.Millisecond, cancel)

		started := time.Now()
		_, err := g.client(t).Debit(cancellable, clAnyDebit(t))

		clTransportError(t, err)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want it to wrap context.Canceled", err)
		}
		if elapsed := time.Since(started); elapsed > 5*time.Second {
			t.Errorf("cancellation took %v", elapsed)
		}
	})

	t.Run("a caller's deadline shorter than the configured timeout wins", func(t *testing.T) {
		g := clNewGateway(t)
		g.stub(http.MethodPost, g.transactionPath("debit"), clScripted{Status: 200, Body: "{}", Delay: 10 * time.Second})
		short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()

		_, err := g.client(t).Debit(short, clAnyDebit(t))

		clTransportError(t, err)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want it to wrap context.DeadlineExceeded", err)
		}
	})

	t.Run("unreachable hosts are transport failures", func(t *testing.T) {
		g := clNewGateway(t)
		config := g.config(t)
		g.server.Close() // the port is now refused
		offline := clBuild(t, config)

		_, err := offline.Debit(ctx, clAnyDebit(t))

		clTransportError(t, err)
	})

	t.Run("a failing round tripper is a transport failure and is not retried", func(t *testing.T) {
		g := clNewGateway(t)
		cause := errors.New("boom")
		attempts := 0
		client := clFailingClient(t, g.signingConfig(t), cause, &attempts)

		_, err := client.Debit(ctx, clAnyDebit(t))

		transport := clTransportError(t, err)
		if !errors.Is(err, cause) || !errors.Is(transport.Cause, cause) {
			t.Errorf("err = %v, want it to wrap %v", err, cause)
		}
		if attempts != 1 {
			t.Errorf("the payment was attempted %d times, want exactly 1", attempts)
		}
	})

	t.Run("a base URL that cannot form a request is a library error, not a transport failure", func(t *testing.T) {
		config := bankart.Config{BaseURL: "http://[::1", APIKey: clAPIKey, Username: clUsername, Password: clPassword, Timeout: time.Second}
		client := clBuild(t, config)

		_, err := client.Debit(ctx, clAnyDebit(t))

		var plain *bankart.Error
		if !errors.As(err, &plain) {
			t.Fatalf("err = %v (%T), want *bankart.Error", err, err)
		}
		if !errors.Is(err, bankart.ErrBankart) || !strings.Contains(plain.Message, "Could not build the request") || plain.Cause == nil {
			t.Errorf("error = %+v", plain)
		}
		var transport *bankart.TransportError
		if errors.As(err, &transport) {
			t.Error("a request that was never built is a TransportError")
		}
	})

	t.Run("an oversized response is bounded rather than read to the end", func(t *testing.T) {
		g := clNewGateway(t)
		huge := `{"success":true,"uuid":"u","returnType":"FINISHED","padding":"` + strings.Repeat("x", 2<<20) + `"}`
		g.stubTransaction("debit", huge)

		_, err := g.client(t).Debit(ctx, clAnyDebit(t))

		// Cut at a megabyte the document is no longer JSON, which is how it is reported.
		apiError := clAPIError(t, err)
		if len(apiError.RawBody) != 1<<20 {
			t.Errorf("RawBody holds %d bytes, want 1 MiB", len(apiError.RawBody))
		}
	})

	t.Run("a request the library refuses is refused before anything is sent", func(t *testing.T) {
		g := clNewGateway(t)
		client := g.client(t)
		tooPrecise := clAmount("9.9999")
		cases := map[string]func() error{
			"debit with a blank merchantTransactionId": func() error {
				_, err := client.Debit(ctx, bankart.PaymentRequest{Amount: clAmount("1.00"), Currency: "EUR"})
				return err
			},
			"debit with four decimals": func() error {
				_, err := client.Debit(ctx, bankart.PaymentRequest{MerchantTransactionID: "tx", Amount: tooPrecise, Currency: "EUR"})
				return err
			},
			"debit with a blank currency": func() error {
				_, err := client.Debit(ctx, bankart.PaymentRequest{MerchantTransactionID: "tx", Amount: clAmount("1.00")})
				return err
			},
			"preauthorize with a blank merchantTransactionId": func() error {
				_, err := client.Preauthorize(ctx, bankart.PaymentRequest{Amount: clAmount("1.00"), Currency: "EUR"})
				return err
			},
			"capture with no reference": func() error {
				_, err := client.Capture(ctx, bankart.CaptureRequest{MerchantTransactionID: "tx", Amount: clAmount("1.00"), Currency: "EUR"})
				return err
			},
			"void with nothing": func() error { _, err := client.Void(ctx, bankart.VoidRequest{}); return err },
			"refund with four decimals": func() error {
				_, err := client.Refund(ctx, bankart.RefundRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: tooPrecise, Currency: "EUR"})
				return err
			},
			"register with nothing": func() error { _, err := client.Register(ctx, bankart.RegisterRequest{}); return err },
			"deregister with nothing": func() error {
				_, err := client.Deregister(ctx, bankart.DeregisterRequest{})
				return err
			},
			"payout with neither a reference nor a token": func() error {
				_, err := client.Payout(ctx, bankart.PayoutRequest{MerchantTransactionID: "tx", Amount: clAmount("1.00"), Currency: "EUR"})
				return err
			},
			"incremental authorization with nothing": func() error {
				_, err := client.IncrementalAuthorization(ctx, bankart.IncrementalAuthorizationRequest{})
				return err
			},
			"a schedule that is missing its period": func() error {
				schedule := bankart.Schedule{Amount: clAmount("1.00"), Currency: "EUR", PeriodUnit: bankart.PeriodUnitMonth}
				_, err := client.Debit(ctx, bankart.PaymentRequest{MerchantTransactionID: "tx", Amount: clAmount("1.00"), Currency: "EUR", Schedule: &schedule})
				return err
			},
			"a pay-by-link that expires in no time": func() error {
				link := bankart.PayByLink{ExpirationInMinute: clIntPtr(0)}
				_, err := client.Debit(ctx, bankart.PaymentRequest{MerchantTransactionID: "tx", Amount: clAmount("1.00"), Currency: "EUR", PayByLink: &link})
				return err
			},
		}
		for name, call := range cases {
			err := call()
			if !errors.Is(err, payments.ErrInvalidArgument) {
				t.Errorf("%s: err = %v, want an invalid-argument error", name, err)
			}
			if errors.Is(err, bankart.ErrBankart) {
				t.Errorf("%s: a refusal made before sending is reported as a gateway failure: %v", name, err)
			}
		}
		g.noRequests(t)
	})

	t.Run("every operation reports a dead gateway as a transport failure", func(t *testing.T) {
		g := clNewGateway(t)
		client := g.client(t)
		g.server.Close()
		capture := clMust(bankart.NewCaptureRequest("tx", "ref", clAmount("1.00"), "EUR"))
		start := clMust(bankart.NewStartScheduleRequestBuilder("reg").Build())
		update := clMust(bankart.UpdateScheduleRequestOfAmount(clAmount("1.00")))
		cont := clMust(bankart.NewContinueScheduleRequest("2026-04-14T01:00:00+00:00"))
		register := clMust(bankart.NewRegisterRequestBuilder("tx").Build())
		calls := map[string]func() error{
			"preauthorize":      func() error { _, err := client.Preauthorize(ctx, clAnyDebit(t)); return err },
			"capture":           func() error { _, err := client.Capture(ctx, capture); return err },
			"register":          func() error { _, err := client.Register(ctx, register); return err },
			"startSchedule":     func() error { _, err := client.StartSchedule(ctx, start); return err },
			"updateSchedule":    func() error { _, err := client.UpdateSchedule(ctx, "sc", update); return err },
			"showSchedule":      func() error { _, err := client.ShowSchedule(ctx, "sc"); return err },
			"pauseSchedule":     func() error { _, err := client.PauseSchedule(ctx, "sc"); return err },
			"continue":          func() error { _, err := client.ContinueSchedule(ctx, "sc", cont); return err },
			"cancelSchedule":    func() error { _, err := client.CancelSchedule(ctx, "sc"); return err },
			"options":           func() error { _, err := client.Options(ctx, "bankList", bankart.OptionsRequestEmpty()); return err },
			"statusByUuid":      func() error { _, err := client.StatusByUUID(ctx, "u"); return err },
			"statusByMtxId":     func() error { _, err := client.StatusByMerchantTransactionID(ctx, "m"); return err },
			"startCheckout":     func() error { _, err := client.StartCheckout(ctx, clAnyDebit(t)); return err },
			"startRegistration": func() error { _, err := client.StartRegistration(ctx, register); return err },
		}
		for name, call := range calls {
			if err := call(); err != nil {
				var transport *bankart.TransportError
				if !errors.As(err, &transport) {
					t.Errorf("%s: err = %v (%T), want *bankart.TransportError", name, err, err)
				}
			} else {
				t.Errorf("%s: no error from a dead gateway", name)
			}
		}
	})

	t.Run("a server error that states no verdict leaves every operation's outcome unknown", func(t *testing.T) {
		refund := clMust(bankart.NewRefundRequest("tx", "ref", clAmount("1.00"), "EUR"))
		capture := clMust(bankart.NewCaptureRequest("tx", "ref", clAmount("1.00"), "EUR"))
		void := clMust(bankart.NewVoidRequest("tx", "ref"))
		payout := bankart.PayoutRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: clAmount("1.00"), Currency: "EUR"}
		raise := bankart.IncrementalAuthorizationRequest{
			MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: clAmount("1.00"), Currency: "EUR",
		}
		register := clMust(bankart.NewRegisterRequestBuilder("tx").Build())
		deregister := bankart.DeregisterRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref"}
		start := clMust(bankart.NewStartScheduleRequestBuilder("reg").Build())
		update := clMust(bankart.UpdateScheduleRequestOfAmount(clAmount("1.00")))
		cont := clMust(bankart.NewContinueScheduleRequest("2026-04-14T01:00:00+00:00"))
		calls := map[string]func(*bankart.Client) error{
			"debit":         func(c *bankart.Client) error { _, err := c.Debit(ctx, clAnyDebit(t)); return err },
			"preauthorize":  func(c *bankart.Client) error { _, err := c.Preauthorize(ctx, clAnyDebit(t)); return err },
			"capture":       func(c *bankart.Client) error { _, err := c.Capture(ctx, capture); return err },
			"void":          func(c *bankart.Client) error { _, err := c.Void(ctx, void); return err },
			"refund":        func(c *bankart.Client) error { _, err := c.Refund(ctx, refund); return err },
			"payout":        func(c *bankart.Client) error { _, err := c.Payout(ctx, payout); return err },
			"incremental":   func(c *bankart.Client) error { _, err := c.IncrementalAuthorization(ctx, raise); return err },
			"register":      func(c *bankart.Client) error { _, err := c.Register(ctx, register); return err },
			"deregister":    func(c *bankart.Client) error { _, err := c.Deregister(ctx, deregister); return err },
			"startSchedule": func(c *bankart.Client) error { _, err := c.StartSchedule(ctx, start); return err },
			"update":        func(c *bankart.Client) error { _, err := c.UpdateSchedule(ctx, "sc", update); return err },
			"pause":         func(c *bankart.Client) error { _, err := c.PauseSchedule(ctx, "sc"); return err },
			"continue":      func(c *bankart.Client) error { _, err := c.ContinueSchedule(ctx, "sc", cont); return err },
			"cancel":        func(c *bankart.Client) error { _, err := c.CancelSchedule(ctx, "sc"); return err },
			"show":          func(c *bankart.Client) error { _, err := c.ShowSchedule(ctx, "sc"); return err },
			"statusByUuid":  func(c *bankart.Client) error { _, err := c.StatusByUUID(ctx, "u"); return err },
			"statusByMtxId": func(c *bankart.Client) error { _, err := c.StatusByMerchantTransactionID(ctx, "m"); return err },
			"options": func(c *bankart.Client) error {
				_, err := c.Options(ctx, "bankList", bankart.OptionsRequestEmpty())
				return err
			},
		}
		answers := map[string]clScripted{
			"JSON": {Status: 503, Body: `{"message":"Service Unavailable","status":"503"}`},
			"HTML": {Status: 504, Body: "<html>Gateway Time-out</html>"},
		}
		for name, call := range calls {
			for kind, answer := range answers {
				t.Run(name+" "+kind, func(t *testing.T) {
					client := clFixedAnswer(t, answer)

					apiError := clAPIError(t, call(client))

					if !apiError.OutcomeUnknown {
						t.Error("OutcomeUnknown = false, want true")
					}
					if apiError.HTTPStatus != answer.Status || apiError.RawBody != answer.Body {
						t.Errorf("error = %+v, want the status and the body as they came", apiError)
					}
				})
			}
		}
	})

	t.Run("an answer the gateway states under a server error is still that answer", func(t *testing.T) {
		client := clFixedAnswer(t, clScripted{Status: 500, Body: `{"success":true,"uuid":"u","returnType":"FINISHED"}`})
		if response, err := client.Debit(ctx, clAnyDebit(t)); err != nil || response.ReturnType != bankart.ReturnFinished {
			t.Errorf("debit: response = %+v, err = %v", response, err)
		}
		client = clFixedAnswer(t, clScripted{Status: 500, Body: fixtures.Bankart("status-transaction-error.json")})
		if response, err := client.StatusByUUID(ctx, "u"); err != nil || response.TransactionStatus != "ERROR" {
			t.Errorf("status: response = %+v, err = %v", response, err)
		}
		client = clFixedAnswer(t, clScripted{Status: 500, Body: fixtures.Bankart("schedule-cancelled.json")})
		if response, err := client.CancelSchedule(ctx, "sc"); err != nil || response.NewStatus != bankart.ScheduleCancelled {
			t.Errorf("cancel: response = %+v, err = %v", response, err)
		}
		client = clFixedAnswer(t, clScripted{Status: 500, Body: fixtures.Bankart("options-error.json")})
		if response, err := client.Options(ctx, "x", bankart.OptionsRequestEmpty()); err != nil || response.Success {
			t.Errorf("options: response = %+v, err = %v", response, err)
		}
	})

	t.Run("an unknown outcome still carries the code the answer named", func(t *testing.T) {
		client := clFixedAnswer(t, clScripted{Status: 500, Body: `{"success":false,"errorCode":1000}`})

		_, err := client.Debit(ctx, clAnyDebit(t))

		if apiError := clAPIError(t, err); !apiError.OutcomeUnknown || apiError.ErrorCode != 1000 {
			t.Errorf("error = %+v, want an unknown outcome with code 1000", apiError)
		}
	})

	t.Run("a 4xx refusal is known, whatever its body", func(t *testing.T) {
		for _, answer := range []clScripted{
			{Status: 401, Body: "Unauthorized"}, {Status: 404, Body: ""}, {Status: 429, Body: "<html>slow down</html>"},
		} {
			_, err := clFixedAnswer(t, answer).Debit(ctx, clAnyDebit(t))

			if apiError := clAPIError(t, err); apiError.OutcomeUnknown {
				t.Errorf("HTTP %d: OutcomeUnknown = true, want false", answer.Status)
			}
		}
	})

	t.Run("starting a registration with an invalid request is refused before anything is sent", func(t *testing.T) {
		g := clNewGateway(t)

		_, err := g.client(t).StartRegistration(ctx, bankart.RegisterRequest{})

		if !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("err = %v, want an invalid-argument error", err)
		}
		g.noRequests(t)
	})

	t.Run("a request that cannot be serialised is refused before anything is sent", func(t *testing.T) {
		g := clNewGateway(t)

		_, err := g.client(t).Options(ctx, "bankList", bankart.OptionsRequestOf(map[string]any{"unsupported": make(chan int)}))

		if err == nil {
			t.Fatal("Options accepted a parameter that has no JSON form")
		}
		g.noRequests(t)
	})

	// ------------------------------------------------------------------ status

	t.Run("status by uuid reads the documented response", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.statusPath("getByUuid", "7f3c91e2a4d05b8e6c15")
		g.ok(http.MethodGet, path, fixtures.Bankart("status-success.json"))

		status, err := g.client(t).StatusByUUID(ctx, "7f3c91e2a4d05b8e6c15")
		if err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if recorded.Method != http.MethodGet || recorded.URI != path || len(recorded.Body) != 0 {
			t.Errorf("request = %s %s (%d body bytes)", recorded.Method, recorded.URI, len(recorded.Body))
		}
		if !status.Success || status.TransactionStatus != "SUCCESS" || status.UUID != "7f3c91e2a4d05b8e6c15" ||
			status.MerchantTransactionID != "2026-03-14-0001" {
			t.Errorf("status = %+v", status)
		}
		// The status example spells this lowercase where every other example uses upper.
		if status.TransactionType != bankart.TypeDebit {
			t.Errorf("TransactionType = %q", status.TransactionType)
		}
		if status.Amount == nil || status.Amount.Cmp(clAmount("9.99")) != 0 {
			t.Errorf("Amount = %v", status.Amount)
		}
		if status.Customer == nil || status.Customer.Company != "Northwind Ltd." {
			t.Errorf("Customer = %+v", status.Customer)
		}
		// Nested under "creditcardData" here, flat in the notifications. Both must read.
		if card, ok := status.CardData(); !ok || card.LastFourDigits != "4321" {
			t.Errorf("CardData = %+v, %v", card, ok)
		}
		if value, ok := status.ExtraData.Get("orderRef"); !ok || value != "A-1001" {
			t.Errorf("ExtraData[orderRef] = %v, %v", value, ok)
		}
		if len(status.Errors) != 0 {
			t.Errorf("Errors = %v", status.Errors)
		}
	})

	t.Run("status requests are signed too", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.statusPath("getByUuid", "u1")
		g.ok(http.MethodGet, path, `{"success":true}`)

		if _, err := g.client(t).StatusByUUID(ctx, "u1"); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		clAssertSignature(t, recorded, http.MethodGet, path)
		clAssertBasicAuth(t, recorded)
	})

	t.Run("status by merchant transaction id reads transaction errors", func(t *testing.T) {
		g := clNewGateway(t)
		g.ok(http.MethodGet, g.statusPath("getByMerchantTransactionId", "2026-03-14-0001"), fixtures.Bankart("status-transaction-error.json"))

		status, err := g.client(t).StatusByMerchantTransactionID(ctx, "2026-03-14-0001")
		if err != nil {
			t.Fatal(err)
		}

		if !status.Success {
			t.Error("the lookup worked, but Success is false")
		}
		if status.TransactionStatus != "ERROR" {
			t.Errorf("TransactionStatus = %q: the payment did not work", status.TransactionStatus)
		}
		// The status API names these message/code, not errorMessage/errorCode, and sends code as text.
		want := bankart.StatusError{Message: "The payment was not completed.", Code: "1234", AdapterMessage: "Issuer declined.", AdapterCode: "1000"}
		if len(status.Errors) != 1 || status.Errors[0] != want {
			t.Errorf("Errors = %+v, want [%+v]", status.Errors, want)
		}
	})

	t.Run("an unknown transaction is error 8001 and is raised", func(t *testing.T) {
		g := clNewGateway(t)
		g.ok(http.MethodGet, g.statusPath("getByUuid", "nope"), `{"success":false,"errorMessage":"Transaction not found","errorCode":8001}`)

		_, err := g.client(t).StatusByUUID(ctx, "nope")

		if apiError := clAPIError(t, err); apiError.ErrorCode != 8001 {
			t.Errorf("ErrorCode = %d", apiError.ErrorCode)
		}
	})

	t.Run("a merchant transaction ID with URL-unsafe characters is encoded into the path", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.statusPath("getByMerchantTransactionId", "order%2F42%20b")
		g.ok(http.MethodGet, path, `{"success":true}`)

		status, err := g.client(t).StatusByMerchantTransactionID(ctx, "order/42 b")
		if err != nil {
			t.Fatal(err)
		}

		if !status.Success {
			t.Error("the lookup did not succeed")
		}
		clAssertSignature(t, g.only(t), http.MethodGet, path)
	})

	t.Run("path segments encode everything but letters, digits and . - * _", func(t *testing.T) {
		g := clNewGateway(t)
		identifier := "aZ09.-*_ /?#&=+%é"
		path := g.statusPath("getByUuid", "aZ09.-*_%20%2F%3F%23%26%3D%2B%25%C3%A9")
		g.ok(http.MethodGet, path, `{"success":true}`)

		if _, err := g.client(t).StatusByUUID(ctx, identifier); err != nil {
			t.Fatal(err)
		}

		if got := g.only(t).URI; got != path {
			t.Errorf("URI = %q, want %q", got, path)
		}
	})

	// ------------------------------------------------------------------ error surface

	t.Run("the transaction error carries the gateway's response", func(t *testing.T) {
		response := bankart.TransactionResponse{
			UUID: "uuid-9", PurchaseID: "pid", ReturnType: bankart.ReturnError, PaymentMethod: "Creditcard",
			Errors: []bankart.TransactionError{{ErrorMessage: "Stolen card", ErrorCode: 2016, AdapterMessage: "declined", AdapterCode: "05"}},
		}

		err := bankart.NewTransactionFailedError(response)

		if err.UUID() != "uuid-9" {
			t.Errorf("UUID = %q", err.UUID())
		}
		if err.Response.PurchaseID != "pid" || err.Response.PaymentMethod != "Creditcard" {
			t.Errorf("Response = %+v", err.Response)
		}
		if len(err.Errors()) != 1 {
			t.Errorf("Errors = %v", err.Errors())
		}
		first, ok := err.FirstError()
		if !ok || first.ErrorCode != 2016 {
			t.Errorf("FirstError = %+v, %v", first, ok)
		}
		for _, part := range []string{"uuid-9", "2016", "Stolen card"} {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("Error() = %q does not contain %q", err.Error(), part)
			}
		}
		if !errors.Is(err, bankart.ErrBankart) {
			t.Error("a failed transaction does not match ErrBankart")
		}
	})

	t.Run("an ERROR with no errors array still produces a usable message", func(t *testing.T) {
		err := bankart.NewTransactionFailedError(bankart.TransactionResponse{UUID: "uuid-9", ReturnType: bankart.ReturnError})

		if !strings.Contains(err.Error(), "uuid-9") || !strings.Contains(err.Error(), "without a reported error") {
			t.Errorf("Error() = %q", err.Error())
		}
		if first, ok := err.FirstError(); ok {
			t.Errorf("FirstError = %+v, want none", first)
		}
		if len(err.Errors()) != 0 {
			t.Errorf("Errors = %v", err.Errors())
		}
	})

	t.Run("the hierarchy is rooted in ErrBankart", func(t *testing.T) {
		cause := errors.New("cause")
		all := map[string]error{
			"Error":                  &bankart.Error{Message: "m", Cause: cause},
			"APIError":               &bankart.APIError{Message: "m", ErrorCode: 1, HTTPStatus: 200, RawBody: "{}"},
			"TransportError":         &bankart.TransportError{Message: "m", Cause: cause},
			"SignatureError":         &bankart.SignatureError{Message: "m"},
			"NotificationError":      &bankart.NotificationError{Message: "m", Cause: cause},
			"TransactionFailedError": bankart.NewTransactionFailedError(bankart.TransactionResponse{}),
		}
		for name, err := range all {
			if !errors.Is(err, bankart.ErrBankart) {
				t.Errorf("%s does not match ErrBankart", name)
			}
			if errors.Is(err, payments.ErrInvalidArgument) || errors.Is(err, payments.ErrPayment) {
				t.Errorf("%s matches an error family it does not belong to", name)
			}
			wrapped := errors.Join(errors.New("context"), err)
			if !errors.Is(wrapped, bankart.ErrBankart) {
				t.Errorf("%s does not match ErrBankart once wrapped", name)
			}
		}
		for _, name := range []string{"Error", "TransportError", "NotificationError"} {
			if !errors.Is(all[name], cause) {
				t.Errorf("%s does not unwrap to its cause", name)
			}
		}
		for _, name := range []string{"APIError", "SignatureError", "TransactionFailedError"} {
			if errors.Unwrap(all[name]) != nil {
				t.Errorf("%s unwraps to something", name)
			}
		}
		if got := (&bankart.Error{Message: "m"}).Unwrap(); got != nil {
			t.Errorf("Unwrap without a cause = %v", got)
		}
	})
}
