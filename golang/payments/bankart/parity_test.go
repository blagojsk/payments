package bankart_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/blagojsk/payments/golang/internal/fixtures"
	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
)

type parityFile struct {
	SharedSecret string `json:"sharedSecret"`
	ContentType  string `json:"contentType"`
	CallbackURI  string `json:"callbackUri"`
	Date         string `json:"date"`
	Now          string `json:"now"`
	Webhooks     []struct {
		Name      string             `json:"name"`
		Body      string             `json:"body"`
		Signature string             `json:"signature"`
		Headers   map[string]*string `json:"headers"`
		Expect    struct {
			Thrown              string  `json:"thrown"`
			Provider            string  `json:"provider"`
			Reason              string  `json:"reason"`
			OutcomeUnknown      bool    `json:"outcomeUnknown"`
			VerificationFailure bool    `json:"verificationFailure"`
			Event               string  `json:"event"`
			PaymentRef          string  `json:"paymentRef"`
			EventID             string  `json:"eventId"`
			Amount              *string `json:"amount"`
		} `json:"expect"`
	} `json:"webhooks"`
	Schedules struct {
		RefusedPeriodUnits []struct {
			Name       string  `json:"name"`
			PeriodUnit *string `json:"periodUnit"`
			Expect     struct {
				Refused string `json:"refused"`
				Field   string `json:"field"`
			} `json:"expect"`
		} `json:"refusedPeriodUnits"`
		Changes []struct {
			Name       string  `json:"name"`
			Operation  string  `json:"operation"`
			PeriodUnit *string `json:"periodUnit"`
			Request    struct {
				RegistrationUUID string `json:"registrationUuid"`
				Amount           string `json:"amount"`
				Currency         string `json:"currency"`
				PeriodLength     int    `json:"periodLength"`
			} `json:"request"`
			ExpectBody string `json:"expectBody"`
		} `json:"changes"`
	} `json:"schedules"`
	Redirects struct {
		BlankURLs []struct {
			Name        string `json:"name"`
			RedirectURL string `json:"redirectUrl"`
			Expect      struct {
				Refused string `json:"refused"`
				Field   string `json:"field"`
			} `json:"expect"`
		} `json:"blankUrls"`
		Checkouts []struct {
			Name        string `json:"name"`
			RedirectURL string `json:"redirectUrl"`
			Expect      struct {
				Thrown         string `json:"thrown"`
				OutcomeUnknown bool   `json:"outcomeUnknown"`
			} `json:"expect"`
		} `json:"checkouts"`
	} `json:"redirects"`
	ServerErrors []struct {
		Name       string   `json:"name"`
		Operations []string `json:"operations"`
		Status     int      `json:"status"`
		Body       string   `json:"body"`
		Expect     struct {
			Thrown         string `json:"thrown"`
			OutcomeUnknown bool   `json:"outcomeUnknown"`
			Code           string `json:"code"`
		} `json:"expect"`
	} `json:"serverErrors"`
}

func loadParity(t *testing.T) parityFile {
	t.Helper()
	var file parityFile
	if err := json.Unmarshal([]byte(fixtures.Load("bankart/parity.json")), &file); err != nil {
		t.Fatalf("parity.json: %v", err)
	}
	if file.SharedSecret != pvSecret || file.CallbackURI != pvCallbackURI || file.ContentType != pvContentType ||
		file.Now != pvNow.Format("2006-01-02T15:04:05Z") {
		t.Fatalf("parity.json does not match the fixed secret, uri, content type and clock these tests run under")
	}
	return file
}

func parityUnit(text *string) bankart.SchedulePeriodUnit {
	if text == nil {
		return bankart.PeriodUnitUnknown
	}
	return bankart.ParseSchedulePeriodUnit(*text)
}

// TestParityCasesSharedWithJava asserts every case of testdata/bankart/parity.json; the Java SharedParityTest
// asserts the same file, so the two languages cannot drift on what a JSON file can state.
func TestParityCasesSharedWithJava(t *testing.T) {
	file := loadParity(t)

	t.Run("webhooks", func(t *testing.T) {
		provider := pvProvider(t, pvNewGateway(t))
		for _, c := range file.Webhooks {
			t.Run(c.Name, func(t *testing.T) {
				headers := map[string]string{
					"Content-Type": file.ContentType, "Date": file.Date, "X-Date": file.Date, "X-Signature": c.Signature,
				}
				for name, value := range c.Headers {
					if value == nil {
						delete(headers, name)
					} else {
						headers[name] = *value
					}
				}
				event, err := provider.HandleWebhook(pvWebhook(t, c.Body, headers))

				if c.Expect.Thrown == "webhook-verification" {
					if event != nil {
						t.Fatalf("produced the event %#v", event)
					}
					refused := pvPaymentFailure[*payments.WebhookVerificationError](t, err)
					pvAssertEqual(t, "provider", refused.Provider, c.Expect.Provider)
					pvAssertEqual(t, "reason", refused.Reason, c.Expect.Reason)
					return
				}
				if c.Expect.Thrown == "provider-error" {
					if event != nil {
						t.Fatalf("produced the event %#v", event)
					}
					failure := pvPaymentFailure[*payments.ProviderError](t, err)
					pvAssertEqual(t, "provider", failure.Provider, c.Expect.Provider)
					pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, c.Expect.OutcomeUnknown)
					if errors.As(err, new(*payments.WebhookVerificationError)) != c.Expect.VerificationFailure {
						t.Errorf("a verification failure = %v, want %v", !c.Expect.VerificationFailure, c.Expect.VerificationFailure)
					}
					return
				}
				if err != nil {
					t.Fatalf("HandleWebhook: %v", err)
				}
				if c.Expect.Event == "UnknownEvent" {
					unknown := pvEvent[payments.UnknownEvent](t, event)
					pvAssertEqual(t, "eventId", unknown.Header.EventID, c.Expect.EventID)
					return
				}
				if c.Expect.Event != "PaymentSucceeded" {
					t.Fatalf("this suite does not know the expected event %q", c.Expect.Event)
				}
				succeeded := pvEvent[payments.PaymentSucceeded](t, event)
				pvAssertEqual(t, "paymentRef", succeeded.PaymentRef, c.Expect.PaymentRef)
				if (succeeded.Amount == nil) != (c.Expect.Amount == nil) {
					t.Errorf("amount = %v, want %v", succeeded.Amount, c.Expect.Amount)
				}
			})
		}
	})

	t.Run("a schedule refuses an absent or UNKNOWN period unit", func(t *testing.T) {
		length := 1
		for _, c := range file.Schedules.RefusedPeriodUnits {
			t.Run(c.Name, func(t *testing.T) {
				err := bankart.Schedule{
					Amount: payments.MustDecimal("5.00"), Currency: "EUR", PeriodLength: &length, PeriodUnit: parityUnit(c.PeriodUnit),
				}.Validate()

				var refused *payments.InvalidArgumentError
				if !errors.Is(err, payments.ErrInvalidArgument) || !errors.As(err, &refused) || refused.Field != c.Expect.Field {
					t.Errorf("err = %v, want an invalid argument naming %q", err, c.Expect.Field)
				}
			})
		}
	})

	t.Run("a schedule change never sends an absent or UNKNOWN period unit", func(t *testing.T) {
		for _, c := range file.Schedules.Changes {
			t.Run(c.Name, func(t *testing.T) {
				g := clNewGateway(t)
				var err error
				switch c.Operation {
				case "start":
					path := g.schedulePath("start")
					g.ok(http.MethodPost, path, fixtures.Bankart("schedule-start-success.json"))
					request := clMust(bankart.NewStartScheduleRequestBuilder(c.Request.RegistrationUUID).
						Amount(clAmount(c.Request.Amount)).Currency(c.Request.Currency).
						PeriodLength(c.Request.PeriodLength).PeriodUnit(parityUnit(c.PeriodUnit)).Build())
					_, err = g.client(t).StartSchedule(context.Background(), request)
				case "update":
					path := g.schedulePath(clScheduleID + "/update")
					g.ok(http.MethodPost, path, fixtures.Bankart("schedule-start-success.json"))
					request := clMust(bankart.NewUpdateScheduleRequestBuilder().
						Amount(clAmount(c.Request.Amount)).Currency(c.Request.Currency).
						PeriodLength(c.Request.PeriodLength).PeriodUnit(parityUnit(c.PeriodUnit)).Build())
					_, err = g.client(t).UpdateSchedule(context.Background(), clScheduleID, request)
				default:
					t.Fatalf("unknown operation %q", c.Operation)
				}
				if err != nil {
					t.Fatal(err)
				}

				if got := string(g.only(t).Body); got != c.ExpectBody {
					t.Errorf("body = %s, want %s", got, c.ExpectBody)
				}
			})
		}
	})

	t.Run("a redirect result refuses a blank URL", func(t *testing.T) {
		for _, c := range file.Redirects.BlankURLs {
			t.Run(c.Name, func(t *testing.T) {
				_, err := bankart.NewRedirectResult(bankart.TransactionResponse{RedirectURL: c.RedirectURL})

				var refused *payments.InvalidArgumentError
				if !errors.Is(err, payments.ErrInvalidArgument) || !errors.As(err, &refused) || refused.Field != c.Expect.Field {
					t.Errorf("err = %v, want an invalid argument naming %q", err, c.Expect.Field)
				}
			})
		}
	})

	t.Run("a REDIRECT answer with a blank URL is a provider error at startCheckout", func(t *testing.T) {
		for _, c := range file.Redirects.Checkouts {
			t.Run(c.Name, func(t *testing.T) {
				g := pvNewGateway(t)
				g.stubTransaction("debit", `{"success":true,"uuid":"u","returnType":"REDIRECT","redirectUrl":"`+c.RedirectURL+`"}`)

				target, err := pvProvider(t, g).StartCheckout(pvPlain(t, "order-1", "9.99"))

				if target != (payments.RedirectTarget{}) {
					t.Errorf("target = %#v, want none", target)
				}
				failure := pvPaymentFailure[*payments.ProviderError](t, err)
				pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, c.Expect.OutcomeUnknown)
			})
		}
	})

	t.Run("a server error is a verdict only when the gateway states one", func(t *testing.T) {
		for _, c := range file.ServerErrors {
			for _, operation := range c.Operations {
				t.Run(operation+": "+c.Name, func(t *testing.T) {
					err := parityCall(t, operation, c.Status, c.Body)

					switch c.Expect.Thrown {
					case "declined":
						declined := pvPaymentFailure[*payments.DeclinedError](t, err)
						pvAssertEqual(t, "declineCode", declined.DeclineCode, c.Expect.Code)
					case "provider-error":
						failure := pvPaymentFailure[*payments.ProviderError](t, err)
						pvAssertEqual(t, "outcomeUnknown", failure.OutcomeUnknown, c.Expect.OutcomeUnknown)
						pvAssertEqual(t, "code", failure.Code, c.Expect.Code)
					default:
						t.Fatalf("unknown expectation %q", c.Expect.Thrown)
					}
				})
			}
		}
	})
}

// parityCall runs one SPI operation against a gateway that answers it with status and body.
func parityCall(t *testing.T, operation string, status int, body string) error {
	t.Helper()
	g := pvNewGateway(t)
	provider := pvProvider(t, g)
	var err error
	switch operation {
	case "checkout":
		g.stub(http.MethodPost, pvTransactionPath("debit"), status, body)
		_, err = provider.StartCheckout(pvPlain(t, "order-1", "9.99"))
	case "refund":
		g.stub(http.MethodPost, pvTransactionPath("refund"), status, body)
		request := clMust(payments.PartialRefund("ref", pvMoney(t, "1.00", "EUR"))).WithMerchantReference("refund-1")
		_, err = provider.Refund(request)
	case "cancel":
		g.stub(http.MethodPost, pvSchedulePath(pvScheduleID, "cancel"), status, body)
		_, err = provider.CancelSubscription(pvScheduleID, false)
	case "reconcile":
		g.stub(http.MethodGet, pvSchedulePath(pvScheduleID, "get"), status, body)
		_, err = provider.Reconcile(pvScheduleID)
	default:
		t.Fatalf("unknown operation %q", operation)
	}
	g.only(t)
	return err
}
