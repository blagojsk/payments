package bankart

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

// The record-to-wire mapping, asserted on the bytes. Expected JSON is written out by hand, so a field renamed or
// reordered in the writer fails here instead of passing on a round trip through itself.

func reqDec(text string) payments.Decimal { return payments.MustDecimal(text) }

func reqBool(b bool) *bool { return &b }

func reqInt(n int) *int { return &n }

// reqOK returns v, and panics when err is set, for the constructors that answer (value, error) in a test that
// builds a fixture rather than testing the constructor.
func reqOK[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// reqWrite writes a request and fails the test when the writer refuses it.
func reqWrite(t *testing.T, request any) string {
	t.Helper()
	body, err := writeRequest(request)
	if err != nil {
		t.Fatalf("writeRequest(%T): %v", request, err)
	}
	return body
}

func reqEqual(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got %s\nwant %s", what, got, want)
	}
}

func reqContains(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("%s\n does not contain %s", got, part)
		}
	}
}

func reqNotContains(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(got, part) {
			t.Errorf("%s\n contains %s", got, part)
		}
	}
}

// reqRefused asserts err is an invalid-argument refusal whose message names every part.
func reqRefused(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected a refusal naming %v, got none", parts)
	}
	if !errors.Is(err, payments.ErrInvalidArgument) {
		t.Errorf("error %v does not match payments.ErrInvalidArgument", err)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not name %q", err.Error(), part)
		}
	}
}

func reqExtra() map[string]string { return map[string]string{"k": "v"} }

func TestWritingRequests(t *testing.T) {
	five := reqDec("5.00")

	t.Run("payment with every field in record order", func(t *testing.T) {
		request := PaymentRequest{
			MerchantTransactionID: "tx-1", Amount: reqDec("10.00"), Currency: "EUR",
			SurchargeAmount: new(reqDec("0.50")), CaptureInMinutes: "30", AdditionalID1: "a1", AdditionalID2: "a2",
			ExtraData: reqExtra(), MerchantMetaData: "meta", ReferenceUUID: "ref-uuid", SuccessURL: "https://s",
			CancelURL: "https://c", ErrorURL: "https://e", CallbackURL: "https://cb", TransactionToken: "tok",
			Description: "desc", WithRegister: reqBool(true), TransactionIndicator: IndicatorCardOnFileMerchantInitiated,
			Customer:         &Customer{FirstName: "Ada"},
			ThreeDSecureData: new(NewThreeDSecureData(ThreeDSMandatory)),
			Schedule:         new(reqOK(ScheduleEvery(1, PeriodUnitMonth, five, "EUR"))),
			PayByLink:        new(reqOK(NewPayByLinkByEmail(reqInt(30)))),
			Language:         "en", IncludeTracing: reqBool(false),
		}

		reqEqual(t, "body", reqWrite(t, request),
			`{"merchantTransactionId":"tx-1","amount":"10.00","currency":"EUR",`+
				`"surchargeAmount":"0.50","captureInMinutes":"30","additionalId1":"a1",`+
				`"additionalId2":"a2","extraData":{"k":"v"},"merchantMetaData":"meta",`+
				`"referenceUuid":"ref-uuid","successUrl":"https://s","cancelUrl":"https://c",`+
				`"errorUrl":"https://e","callbackUrl":"https://cb","transactionToken":"tok",`+
				`"description":"desc","withRegister":true,`+
				`"transactionIndicator":"CARDONFILE-MERCHANT-INITIATED",`+
				`"customer":{"firstName":"Ada"},`+
				`"threeDSecureData":{"3dsecure":"MANDATORY"},`+
				`"schedule":{"amount":"5.00","currency":"EUR","periodLength":1,`+
				`"periodUnit":"MONTH"},`+
				`"payByLink":{"sendByEmail":true,"expirationInMinute":30},`+
				`"language":"en","includeTracing":false}`)
	})

	t.Run("payment with only the mandatory fields omits everything else", func(t *testing.T) {
		request := reqOK(NewPaymentRequestBuilder("tx-1", reqDec("9.99"), "EUR").Build())

		reqEqual(t, "body", reqWrite(t, request),
			`{"merchantTransactionId":"tx-1","amount":"9.99","currency":"EUR"}`)
	})

	t.Run("capture", func(t *testing.T) {
		full := CaptureRequest{
			MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: five, Currency: "EUR", AdditionalID1: "a1",
			AdditionalID2: "a2", ExtraData: reqExtra(), MerchantMetaData: "meta", Description: "desc",
		}
		reqEqual(t, "full", reqWrite(t, full),
			`{"merchantTransactionId":"tx","referenceUuid":"ref","amount":"5.00",`+
				`"currency":"EUR","additionalId1":"a1","additionalId2":"a2",`+
				`"extraData":{"k":"v"},"merchantMetaData":"meta","description":"desc"}`)
		reqEqual(t, "minimal", reqWrite(t, reqOK(NewCaptureRequest("tx", "ref", five, "EUR"))),
			`{"merchantTransactionId":"tx","referenceUuid":"ref","amount":"5.00",`+
				`"currency":"EUR"}`)
	})

	t.Run("void request", func(t *testing.T) {
		full := VoidRequest{
			MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: &five, Currency: "EUR", AdditionalID1: "a1",
			AdditionalID2: "a2", ExtraData: reqExtra(), MerchantMetaData: "meta",
		}
		reqEqual(t, "full", reqWrite(t, full),
			`{"merchantTransactionId":"tx","referenceUuid":"ref","amount":"5.00",`+
				`"currency":"EUR","additionalId1":"a1","additionalId2":"a2",`+
				`"extraData":{"k":"v"},"merchantMetaData":"meta"}`)
		reqEqual(t, "minimal", reqWrite(t, reqOK(NewVoidRequest("tx", "ref"))),
			`{"merchantTransactionId":"tx","referenceUuid":"ref"}`)
	})

	t.Run("refund", func(t *testing.T) {
		request := RefundRequest{
			MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: five, Currency: "EUR", AdditionalID1: "a1",
			AdditionalID2: "a2", ExtraData: reqExtra(), MerchantMetaData: "meta", CallbackURL: "https://cb",
			TransactionToken: "tok", Description: "desc",
		}
		reqEqual(t, "body", reqWrite(t, request),
			`{"merchantTransactionId":"tx","referenceUuid":"ref","amount":"5.00",`+
				`"currency":"EUR","additionalId1":"a1","additionalId2":"a2",`+
				`"extraData":{"k":"v"},"merchantMetaData":"meta",`+
				`"callbackUrl":"https://cb","transactionToken":"tok","description":"desc"}`)
	})

	t.Run("payout", func(t *testing.T) {
		request := PayoutRequest{
			MerchantTransactionID: "tx", Amount: five, Currency: "EUR", ReferenceUUID: "ref", TransactionToken: "tok",
			AdditionalID1: "a1", AdditionalID2: "a2", ExtraData: reqExtra(), MerchantMetaData: "meta",
			CallbackURL: "https://cb", Description: "desc", Customer: &Customer{LastName: "L"},
			PayByLink: new(reqOK(NewPayByLinkWithoutEmail(reqInt(10)))),
		}
		reqEqual(t, "body", reqWrite(t, request),
			`{"merchantTransactionId":"tx","amount":"5.00","currency":"EUR",`+
				`"referenceUuid":"ref","transactionToken":"tok","additionalId1":"a1",`+
				`"additionalId2":"a2","extraData":{"k":"v"},"merchantMetaData":"meta",`+
				`"callbackUrl":"https://cb","description":"desc",`+
				`"customer":{"lastName":"L"},`+
				`"payByLink":{"sendByEmail":false,"expirationInMinute":10}}`)
	})

	t.Run("register", func(t *testing.T) {
		request := RegisterRequest{
			MerchantTransactionID: "tx", AdditionalID1: "a1", AdditionalID2: "a2", ExtraData: reqExtra(),
			MerchantMetaData: "meta", SuccessURL: "https://s", CancelURL: "https://c", ErrorURL: "https://e",
			CallbackURL: "https://cb", TransactionToken: "tok", Description: "desc",
			Customer:         &Customer{Email: "a@b.c"},
			ThreeDSecureData: new(NewThreeDSecureData(ThreeDSOff)),
			Schedule:         new(reqOK(ScheduleEvery(2, PeriodUnitWeek, five, "EUR"))),
			PayByLink:        new(reqOK(NewPayByLinkByEmail(reqInt(5)))),
			Language:         "de",
		}
		reqEqual(t, "body", reqWrite(t, request),
			`{"merchantTransactionId":"tx","additionalId1":"a1","additionalId2":"a2",`+
				`"extraData":{"k":"v"},"merchantMetaData":"meta","successUrl":"https://s",`+
				`"cancelUrl":"https://c","errorUrl":"https://e","callbackUrl":"https://cb",`+
				`"transactionToken":"tok","description":"desc",`+
				`"customer":{"email":"a@b.c"},"threeDSecureData":{"3dsecure":"OFF"},`+
				`"schedule":{"amount":"5.00","currency":"EUR","periodLength":2,`+
				`"periodUnit":"WEEK"},`+
				`"payByLink":{"sendByEmail":true,"expirationInMinute":5},"language":"de"}`)
	})

	t.Run("deregister", func(t *testing.T) {
		full := DeregisterRequest{
			MerchantTransactionID: "tx", ReferenceUUID: "ref", TokenType: TokenNT, AdditionalID1: "a1",
			AdditionalID2: "a2", ExtraData: reqExtra(), MerchantMetaData: "meta",
		}
		reqEqual(t, "full", reqWrite(t, full),
			`{"merchantTransactionId":"tx","referenceUuid":"ref","tokenType":"NT",`+
				`"additionalId1":"a1","additionalId2":"a2","extraData":{"k":"v"},`+
				`"merchantMetaData":"meta"}`)
		reqEqual(t, "minimal", reqWrite(t, reqOK(NewDeregisterRequest("tx", "ref"))),
			`{"merchantTransactionId":"tx","referenceUuid":"ref"}`)
	})

	t.Run("incremental authorization", func(t *testing.T) {
		request := IncrementalAuthorizationRequest{
			MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: five, Currency: "EUR", AdditionalID1: "a1",
			AdditionalID2: "a2", ReferenceSchemeLifecycleIdentifier: "lifecycle", ExtraData: reqExtra(),
			MerchantMetaData: "meta", SuccessURL: "https://s", CancelURL: "https://c", ErrorURL: "https://e",
			CallbackURL: "https://cb", Description: "desc", TransactionIndicator: IndicatorRecurring, Language: "fr",
		}
		reqEqual(t, "body", reqWrite(t, request),
			`{"merchantTransactionId":"tx","referenceUuid":"ref","amount":"5.00",`+
				`"currency":"EUR","additionalId1":"a1","additionalId2":"a2",`+
				`"referenceSchemeLifecycleIdentifier":"lifecycle","extraData":{"k":"v"},`+
				`"merchantMetaData":"meta","successUrl":"https://s","cancelUrl":"https://c",`+
				`"errorUrl":"https://e","callbackUrl":"https://cb","description":"desc",`+
				`"transactionIndicator":"RECURRING","language":"fr"}`)
	})

	t.Run("start and update schedule share one shape", func(t *testing.T) {
		const expected = `{"registrationUuid":"reg","amount":"5.00","currency":"EUR",` +
			`"periodLength":3,"periodUnit":"YEAR","startDateTime":"2030-01-01 00:00:00 UTC",` +
			`"merchantMetaData":"meta","callbackUrl":"https://cb"}`

		start := StartScheduleRequest{
			RegistrationUUID: "reg", Amount: &five, Currency: "EUR", PeriodLength: reqInt(3), PeriodUnit: PeriodUnitYear,
			StartDateTime: "2030-01-01 00:00:00 UTC", MerchantMetaData: "meta", CallbackURL: "https://cb",
		}
		update := UpdateScheduleRequest(start)

		reqEqual(t, "start", reqWrite(t, start), expected)
		reqEqual(t, "update", reqWrite(t, update), expected)
	})

	t.Run("update schedule omits what is not changed", func(t *testing.T) {
		reqEqual(t, "update", reqWrite(t, reqOK(UpdateScheduleRequestOfAmount(reqDec("7.50")))),
			`{"amount":"7.50"}`)
		reqEqual(t, "start", reqWrite(t, StartScheduleRequest{RegistrationUUID: "reg"}),
			`{"registrationUuid":"reg"}`)
	})

	t.Run("continue schedule", func(t *testing.T) {
		reqEqual(t, "body", reqWrite(t, reqOK(NewContinueScheduleRequest("2030-02-02 10:00:00 UTC"))),
			`{"continueDateTime":"2030-02-02 10:00:00 UTC"}`)
	})

	t.Run("options parameters keep their JSON types", func(t *testing.T) {
		// Java writes the parameters in insertion order; a Go map has none, so the keys come out sorted.
		parameters := map[string]any{
			"country": "SI", "amount": reqDec("1E+3"), "flag": true, "ids": []any{1, 2}, "skipped": nil,
		}

		body := reqWrite(t, OptionsRequestOf(parameters))

		reqEqual(t, "body", body, `{"parameters":{"amount":1000,"country":"SI","flag":true,"ids":[1,2]}}`)
		var tree struct {
			Parameters struct {
				Amount json.Number `json:"amount"`
			} `json:"parameters"`
		}
		decoder := json.NewDecoder(strings.NewReader(body))
		decoder.UseNumber()
		if err := decoder.Decode(&tree); err != nil {
			t.Fatalf("not valid JSON: %v", err)
		}
		reqEqual(t, "amount is a JSON number", tree.Parameters.Amount.String(), "1000")
	})

	t.Run("options with no parameters writes an empty object", func(t *testing.T) {
		reqEqual(t, "empty", reqWrite(t, OptionsRequestEmpty()), `{"parameters":{}}`)
		reqEqual(t, "nil", reqWrite(t, OptionsRequest{}), `{}`)
	})

	t.Run("an amount is a decimal string at the scale it was given, never scientific", func(t *testing.T) {
		reqContains(t, reqWrite(t, reqOK(NewCaptureRequest("tx", "ref", reqDec("1E+2"), "EUR"))),
			`"amount":"100"`)
		reqContains(t, reqWrite(t, reqOK(NewCaptureRequest("tx", "ref", reqDec("0.100"), "EUR"))),
			`"amount":"0.100"`)
	})

	t.Run("text is escaped on the wire", func(t *testing.T) {
		body := reqWrite(t, reqOK(NewCaptureRequest("tx\"1", "ref\\", five, "EUR")))

		var tree map[string]any
		if err := json.Unmarshal([]byte(body), &tree); err != nil {
			t.Fatalf("not valid JSON: %v", err)
		}
		reqEqual(t, "merchantTransactionId", tree["merchantTransactionId"].(string), "tx\"1")
		reqEqual(t, "referenceUuid", tree["referenceUuid"].(string), "ref\\")
	})

	t.Run("a pointer is written like the value it points to", func(t *testing.T) {
		request := reqOK(NewCaptureRequest("tx", "ref", five, "EUR"))

		reqEqual(t, "pointer", reqWrite(t, &request), reqWrite(t, request))
	})

	t.Run("refuses anything that is not a request", func(t *testing.T) {
		var nilCapture *CaptureRequest
		for _, c := range []struct {
			what    string
			request any
			message string
		}{
			{"string", "a string", "not a request: string"},
			{"map", map[string]string{}, "not a request"},
			{"unrelated model type", Option{Key: "k", Value: "v"}, "bankart.Option"},
			{"nil", nil, "not a request"},
			{"nil pointer", nilCapture, "not a request: *bankart.CaptureRequest"},
		} {
			body, err := writeRequest(c.request)
			reqRefused(t, err, c.message)
			if body != "" {
				t.Errorf("%s: wrote %q for a refusal", c.what, body)
			}
		}
	})

	t.Run("refuses a value with no JSON rendering instead of panicking", func(t *testing.T) {
		_, err := writeRequest(OptionsRequestOf(map[string]any{"ratio": 1.5}))

		if err == nil || !strings.Contains(err.Error(), "float64") {
			t.Errorf("expected an error naming float64, got %v", err)
		}
	})
}

func TestWritingValueTypes(t *testing.T) {
	t.Run("customer with every field", func(t *testing.T) {
		customer := NewCustomerBuilder().
			Identification("id").FirstName("Ada").LastName("Lovelace").BirthDate("1815-12-10").
			Gender("F").BillingAddress1("b1").BillingAddress2("b2").BillingCity("bc").
			BillingPostcode("bp").BillingState("bs").BillingCountry("GB").BillingPhone("bph").
			ShippingFirstName("sf").ShippingLastName("sl").ShippingCompany("sco").
			ShippingAddress1("s1").ShippingAddress2("s2").ShippingCity("sc").ShippingPostcode("sp").
			ShippingState("ss").ShippingCountry("DE").ShippingPhone("sph").Company("co").
			Email("ada@example.com").EmailVerified(true).IPAddress("10.0.0.1").NationalID("nid").
			ExtraData(reqExtra()).
			PaymentData(PaymentDataOfIBAN(IbanData{IBAN: "DE89", BIC: "COBA", MandateID: "M-1", MandateDate: "2020-01-31"})).
			Build()

		reqEqual(t, "body", reqWrite(t, customer),
			`{"identification":"id","firstName":"Ada","lastName":"Lovelace",`+
				`"birthDate":"1815-12-10","gender":"F","billingAddress1":"b1",`+
				`"billingAddress2":"b2","billingCity":"bc","billingPostcode":"bp",`+
				`"billingState":"bs","billingCountry":"GB","billingPhone":"bph",`+
				`"shippingFirstName":"sf","shippingLastName":"sl","shippingCompany":"sco",`+
				`"shippingAddress1":"s1","shippingAddress2":"s2","shippingCity":"sc",`+
				`"shippingPostcode":"sp","shippingState":"ss","shippingCountry":"DE",`+
				`"shippingPhone":"sph","company":"co","email":"ada@example.com",`+
				`"emailVerified":true,"ipAddress":"10.0.0.1","nationalId":"nid",`+
				`"extraData":{"k":"v"},`+
				`"paymentData":{"ibanData":{"iban":"DE89","bic":"COBA",`+
				`"mandateId":"M-1","mandateDate":"2020-01-31"}}}`)
	})

	t.Run("empty customer is an empty object", func(t *testing.T) {
		reqEqual(t, "body", reqWrite(t, NewCustomerBuilder().Build()), `{}`)
	})

	t.Run("three d secure", func(t *testing.T) {
		full := ThreeDSecureData{
			ThreeDSecure: ThreeDSOptional, SchemeID: "scheme", Channel: "channel", AuthenticationIndicator: "indicator",
			CardholderAuthenticationMethod: "method", CardholderAuthenticationDateTime: "2020-01-01 00:00:00 UTC",
		}
		reqEqual(t, "full", reqWrite(t, full),
			`{"3dsecure":"OPTIONAL","schemeId":"scheme","channel":"channel",`+
				`"authenticationIndicator":"indicator","cardholderAuthenticationMethod":"method",`+
				`"cardholderAuthenticationDateTime":"2020-01-01 00:00:00 UTC"}`)
		reqEqual(t, "mode only", reqWrite(t, NewThreeDSecureData(ThreeDSOff)), `{"3dsecure":"OFF"}`)
		reqEqual(t, "empty", reqWrite(t, ThreeDSecureData{}), `{}`)
	})

	t.Run("schedule", func(t *testing.T) {
		full := reqOK(ScheduleEvery(1, PeriodUnitDay, reqDec("9.99"), "EUR")).
			StartingAt("2030-01-01 00:00:00 UTC").WithMerchantMetaData("m").WithCallbackURL("https://cb")
		reqEqual(t, "full", reqWrite(t, full),
			`{"amount":"9.99","currency":"EUR","periodLength":1,"periodUnit":"DAY",`+
				`"startDateTime":"2030-01-01 00:00:00 UTC","merchantMetaData":"m",`+
				`"callbackUrl":"https://cb"}`)
		reqEqual(t, "zero period", reqWrite(t, reqOK(ScheduleEvery(0, PeriodUnitMonth, reqDec("1"), "USD"))),
			`{"amount":"1","currency":"USD","periodLength":0,"periodUnit":"MONTH"}`)
	})

	t.Run("pay by link", func(t *testing.T) {
		reqEqual(t, "by email", reqWrite(t, reqOK(NewPayByLinkByEmail(reqInt(30)))),
			`{"sendByEmail":true,"expirationInMinute":30}`)
		reqEqual(t, "without email", reqWrite(t, reqOK(NewPayByLinkWithoutEmail(nil))),
			`{"sendByEmail":false}`)
		reqEqual(t, "empty", reqWrite(t, PayByLink{}), `{}`)
	})

	t.Run("payment data", func(t *testing.T) {
		reqEqual(t, "iban", reqWrite(t, PaymentDataOfIBAN(IbanData{IBAN: "DE89"})),
			`{"ibanData":{"iban":"DE89"}}`)
		reqEqual(t, "empty", reqWrite(t, PaymentData{}), `{}`)
	})

	t.Run("iban data", func(t *testing.T) {
		reqEqual(t, "full", reqWrite(t, IbanData{IBAN: "DE89", BIC: "COBA", MandateID: "M-1", MandateDate: "2020-01-31"}),
			`{"iban":"DE89","bic":"COBA","mandateId":"M-1","mandateDate":"2020-01-31"}`)
		reqEqual(t, "empty", reqWrite(t, IbanData{}), `{}`)
	})

	t.Run("a value type is written the same by pointer", func(t *testing.T) {
		customer := Customer{FirstName: "Ada"}

		reqEqual(t, "pointer", reqWrite(t, &customer), reqWrite(t, customer))
	})
}
