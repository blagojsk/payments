package bankart

import (
	"testing"

	"github.com/blagojsk/payments/golang/internal/fixtures"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
)

// The request types reject at construction what the gateway would otherwise reject at a distance. This file is in
// package bankart rather than bankart_test: the writer and the readers it exercises are unexported, since the Java
// tests reach them through the internal Codec.

func reqObject(t *testing.T, body string) *jsonx.Object {
	t.Helper()
	object, err := jsonx.ParseObject(body)
	if err != nil {
		t.Fatalf("test document does not parse: %v", err)
	}
	return object
}

func reqTransactionResponse(t *testing.T, body string) TransactionResponse {
	t.Helper()
	response, err := readTransactionResponse(reqObject(t, body))
	if err != nil {
		t.Fatalf("readTransactionResponse(%s): %v", body, err)
	}
	return response
}

func reqStatusResponse(t *testing.T, body string) StatusResponse {
	t.Helper()
	response, err := readStatusResponse(reqObject(t, body))
	if err != nil {
		t.Fatalf("readStatusResponse(%s): %v", body, err)
	}
	return response
}

func reqScheduleFixture(t *testing.T, name string) ScheduleResponse {
	t.Helper()
	response, err := readScheduleResponse(reqObject(t, fixtures.Bankart(name)))
	if err != nil {
		t.Fatalf("readScheduleResponse(%s): %v", name, err)
	}
	return response
}

func reqCheck[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestModel(t *testing.T) {
	t.Run("amounts serialise as strings with a dot, never as JSON numbers", func(t *testing.T) {
		request := reqOK(NewPaymentRequestBuilder("tx-1", reqDec("9.99"), "EUR").Build())

		body := reqWrite(t, request)

		reqContains(t, body, `"amount":"9.99"`)
		reqNotContains(t, body, `"amount":9.99`)
	})

	t.Run("amounts never go out in scientific notation", func(t *testing.T) {
		request := reqOK(NewPaymentRequestBuilder("tx-1", reqDec("9.99E+2"), "EUR").Build())

		reqContains(t, reqWrite(t, request), `"amount":"999"`)
	})

	t.Run("more than three decimals is refused where the caller can still see why", func(t *testing.T) {
		_, err := NewPaymentRequestBuilder("tx-1", reqDec("9.9999"), "EUR").Build()
		reqRefused(t, err, "at most 3 decimals")

		_, err = NewPaymentRequestBuilder("tx-1", reqDec("1.00"), "EUR").SurchargeAmount(reqDec("0.12345")).Build()
		reqRefused(t, err, "surchargeAmount")
	})

	t.Run("accepts exactly three decimals", func(t *testing.T) {
		request := reqOK(NewPaymentRequestBuilder("tx-1", reqDec("9.999"), "EUR").Build())

		if request.Amount.Cmp(reqDec("9.999")) != 0 {
			t.Errorf("amount %s is not 9.999", request.Amount)
		}
	})

	t.Run("rejects missing mandatory fields", func(t *testing.T) {
		_, err := NewPaymentRequestBuilder("", reqDec("1"), "EUR").Build()
		reqRefused(t, err, "merchantTransactionId")

		_, err = NewPaymentRequestBuilder("tx-1", reqDec("1"), " ").Build()
		reqRefused(t, err, "currency")

		// Java's third case, a null amount, has no Go counterpart: payments.Decimal is a value, and its zero is 0.
	})

	t.Run("null optional fields are omitted from the body entirely", func(t *testing.T) {
		body := reqWrite(t, reqOK(NewPaymentRequestBuilder("tx-1", reqDec("1.00"), "EUR").Build()))

		reqNotContains(t, body, "null", "customer", "captureInMinutes")
	})

	t.Run("builds a full payment request", func(t *testing.T) {
		customer := NewCustomerBuilder().
			Identification("c0001").FirstName("Ana").LastName("Petrova").BirthDate("1990-10-10").
			Gender("M").BillingAddress1("Orchard Lane 1").BillingAddress2("Orchard Lane 2").
			BillingCity("Victoria").BillingPostcode("V8W").BillingState("British Columbia").
			BillingCountry("CA").BillingPhone("1234567890").ShippingFirstName("Ana").
			ShippingLastName("Petrova").ShippingCompany("Big Company Inc.").ShippingAddress1("Yellow alley 3").
			ShippingAddress2("Yellow alley 4").ShippingCity("Victoria").ShippingPostcode("V8W").
			ShippingState("British Columbia").ShippingCountry("CA").ShippingPhone("1234567890").
			Company("Ana's Ceramics Studio").Email("ana.petrova@example.com").EmailVerified(false).
			IPAddress("127.0.0.1").NationalID("123123").ExtraData(map[string]string{"someCustomerDataKey": "value"}).
			PaymentData(PaymentDataOfIBAN(IbanData{IBAN: "AT483200000012345864", BIC: "ABC", MandateID: "1234", MandateDate: "2026-03-01"})).
			Build()

		request := reqOK(NewPaymentRequestBuilder("2026-03-14-0001", reqDec("9.99"), "EUR").
			SurchargeAmount(reqDec("0.9")).
			AdditionalID1("x0001").AdditionalID2("y0001").
			ExtraData(map[string]string{"orderRef": "A-1001"}).
			MerchantMetaData("plan=basic").
			ReferenceUUID("bcdef23456bcdef23456").
			RedirectURLs("https://example.com/success", "https://example.com/cancel",
				"https://example.com/error", "https://example.com/callback").
			TransactionToken("ix::tRaNsAcT1OnToK3N").
			Description("Example Product").
			WithRegister(true).
			TransactionIndicator(IndicatorInitial).
			Customer(customer).
			ThreeDSecureData(NewThreeDSecureData(ThreeDSMandatory)).
			Language("en").
			IncludeTracing(true).
			Build())

		reqContains(t, reqWrite(t, request),
			`"merchantTransactionId":"2026-03-14-0001"`,
			`"surchargeAmount":"0.9"`,
			`"successUrl":"https://example.com/success"`,
			`"cancelUrl":"https://example.com/cancel"`,
			`"errorUrl":"https://example.com/error"`,
			`"callbackUrl":"https://example.com/callback"`,
			`"withRegister":true`,
			`"transactionIndicator":"INITIAL"`,
			`"3dsecure":"MANDATORY"`,
			`"iban":"AT483200000012345864"`,
			`"includeTracing":true`,
			`"additionalId1":"x0001"`,
			`"description":"Example Product"`)
		reqCheck(t, "customer email", request.Customer.Email, "ana.petrova@example.com")
		if request.Customer.EmailVerified == nil || *request.Customer.EmailVerified {
			t.Errorf("emailVerified: got %v, want false", request.Customer.EmailVerified)
		}
	})

	t.Run("the merchant-initiated indicator keeps its hyphenated wire spelling", func(t *testing.T) {
		request := reqOK(NewPaymentRequestBuilder("tx-1", reqDec("1"), "EUR").
			TransactionIndicator(IndicatorCardOnFileMerchantInitiated).Build())

		reqContains(t, reqWrite(t, request), `"transactionIndicator":"CARDONFILE-MERCHANT-INITIATED"`)
	})

	t.Run("captures voids refunds and deregisters validate their reference", func(t *testing.T) {
		one := reqDec("1")

		_, err := NewCaptureRequest("tx", "", one, "EUR")
		reqRefused(t, err, "referenceUuid")
		_, err = NewVoidRequest("tx", "")
		reqRefused(t, err, "referenceUuid")
		_, err = NewRefundRequest("", "ref", one, "EUR")
		reqRefused(t, err, "merchantTransactionId")
		_, err = NewDeregisterRequest("tx", " ")
		reqRefused(t, err, "referenceUuid")
		_, err = NewCaptureRequest("tx", "ref", one, "")
		reqRefused(t, err, "currency")
		_, err = NewRefundRequest("tx", "ref", one, "")
		reqRefused(t, err, "currency")

		tooPrecise := reqDec("1.00001")
		reqRefused(t, VoidRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: &tooPrecise, Currency: "EUR"}.Validate(),
			"amount")
		reqRefused(t, CaptureRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: tooPrecise, Currency: "EUR"}.Validate(),
			"amount")
		reqRefused(t, RefundRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: tooPrecise, Currency: "EUR"}.Validate(),
			"amount")

		// Java's two null-amount cases (CaptureRequest.of and RefundRequest.of with null) have no Go counterpart.
	})

	t.Run("a payout with no destination is refused rather than round-tripped", func(t *testing.T) {
		one := reqDec("1")

		reqRefused(t, PayoutRequest{MerchantTransactionID: "tx", Amount: one, Currency: "EUR"}.Validate(),
			"referenceUuid or transactionToken")
		reqRefused(t, PayoutRequest{MerchantTransactionID: "tx", Amount: one, Currency: "EUR", ReferenceUUID: " ", TransactionToken: "  "}.Validate(),
			"referenceUuid or transactionToken")
		reqCheck(t, "toReference", reqOK(NewPayoutRequestToReference("tx", "ref", one, "EUR")).ReferenceUUID, "ref")
		withToken := PayoutRequest{MerchantTransactionID: "tx", Amount: one, Currency: "EUR", TransactionToken: "token"}
		if err := withToken.Validate(); err != nil {
			t.Errorf("a payout with a token is refused: %v", err)
		}
		reqCheck(t, "transactionToken", withToken.TransactionToken, "token")
		reqRefused(t, PayoutRequest{Amount: one, Currency: "EUR", ReferenceUUID: "ref"}.Validate(), "merchantTransactionId")
		reqRefused(t, PayoutRequest{MerchantTransactionID: "tx", Amount: one, ReferenceUUID: "ref"}.Validate(), "currency")

		// Java's last case, a null amount, has no Go counterpart.
	})

	t.Run("builds a register request", func(t *testing.T) {
		customer := NewCustomerBuilder().FirstName("Ana").Build()
		request := reqOK(NewRegisterRequestBuilder("2026-03-14-0005").
			AdditionalID1("x0001").AdditionalID2("y0001").
			ExtraData(map[string]string{"orderRef": "A-1001"}).
			MerchantMetaData("plan=basic").
			RedirectURLs("https://example.com/success", "https://example.com/cancel",
				"https://example.com/error", "https://example.com/callback").
			TransactionToken("ix::tok").
			Description("This is a register").
			Customer(customer).
			ThreeDSecureData(NewThreeDSecureData(ThreeDSOptional)).
			Language("en").
			Build())

		reqContains(t, reqWrite(t, request),
			`"merchantTransactionId":"2026-03-14-0005"`,
			`"description":"This is a register"`,
			`"3dsecure":"OPTIONAL"`,
			`"language":"en"`)
		_, err := NewRegisterRequestBuilder("").Build()
		reqRefused(t, err, "merchantTransactionId")
	})

	t.Run("serialises the deregister token type", func(t *testing.T) {
		request := DeregisterRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", TokenType: TokenPAN}

		reqContains(t, reqWrite(t, request), `"tokenType":"PAN"`)
		reqCheck(t, "ALL", TokenAll.Wire(), "ALL")
		reqCheck(t, "NT", TokenNT.Wire(), "NT")
	})

	t.Run("unrecognised enum values degrade to UNKNOWN, as the forward-compatibility rules require", func(t *testing.T) {
		reqCheck(t, "FINISHED", ParseReturnType("FINISHED"), ReturnFinished)
		reqCheck(t, "finished", ParseReturnType("finished"), ReturnFinished)
		reqCheck(t, "SOMETHING_NEW", ParseReturnType("SOMETHING_NEW"), ReturnUnknown)
		reqCheck(t, "empty", ParseReturnType(""), ReturnUnknown)
		reqCheck(t, "HTML wire", ReturnHTML.Wire(), "HTML")

		reqCheck(t, "iframe", ParseRedirectType("iframe"), RedirectIframe)
		reqCheck(t, "3ds", ParseRedirectType("3ds"), RedirectThreeDS)
		reqCheck(t, "fullpage", ParseRedirectType("fullpage"), RedirectFullPage)
		reqCheck(t, "hologram", ParseRedirectType("hologram"), RedirectUnknown)
		reqCheck(t, "empty", ParseRedirectType(""), RedirectUnknown)
		reqCheck(t, "3ds wire", RedirectThreeDS.Wire(), "3ds")

		reqCheck(t, "CHARGEBACK-REVERSAL", ParseTransactionType("CHARGEBACK-REVERSAL"), TypeChargebackReversal)
		reqCheck(t, "debit", ParseTransactionType("debit"), TypeDebit)
		reqCheck(t, "brand-new", ParseTransactionType("brand-new"), TypeUnknown)
		reqCheck(t, "empty", ParseTransactionType(""), TypeUnknown)
		reqCheck(t, "PAYOUT wire", TypePayout.Wire(), "PAYOUT")

		reqCheck(t, "cardonfile", ParseTransactionIndicator("cardonfile"), IndicatorCardOnFile)
		reqCheck(t, "nope", ParseTransactionIndicator("nope"), IndicatorUnknown)
		reqCheck(t, "empty", ParseTransactionIndicator(""), IndicatorUnknown)
		reqCheck(t, "MOTO wire", IndicatorMOTO.Wire(), "MOTO")

		reqCheck(t, "mandatory", ParseThreeDSecureMode("mandatory"), ThreeDSMandatory)
		reqCheck(t, "maybe", ParseThreeDSecureMode("maybe"), ThreeDSUnknown)
		reqCheck(t, "empty", ParseThreeDSecureMode(""), ThreeDSUnknown)
		reqCheck(t, "OFF wire", ThreeDSOff.Wire(), "OFF")
	})

	t.Run("returnData parses whether the card fields are flat or nested under a discriminator", func(t *testing.T) {
		flat := `{"success":true,"returnType":"FINISHED","returnData":` +
			`{"_TYPE":"cardData","lastFourDigits":"1111","binBrand":"VISA"}}`
		nested := `{"success":true,"returnType":"FINISHED","returnData":` +
			`{"creditcardData":{"lastFourDigits":"4321","binBrand":"VISA"}}}`

		card, ok := reqTransactionResponse(t, flat).CardData()
		if !ok {
			t.Fatal("flat returnData is not card data")
		}
		reqCheck(t, "flat lastFourDigits", card.LastFourDigits, "1111")

		card, ok = reqTransactionResponse(t, nested).CardData()
		if !ok {
			t.Fatal("nested returnData is not card data")
		}
		reqCheck(t, "nested lastFourDigits", card.LastFourDigits, "4321")
		reqCheck(t, "nested type", card.Type(), "creditcardData")
	})

	t.Run("a variant the discriminator does not name reads as null, never as an empty card", func(t *testing.T) {
		for name, body := range map[string]string{
			"unmapped":                       `{"success":true,"returnType":"FINISHED","returnData":{"_TYPE":"cryptoData","address":"bc1q"}}`,
			"absent":                         `{"success":true,"returnType":"FINISHED"}`,
			"notAnObject":                    `{"success":true,"returnType":"FINISHED","returnData":"unexpected"}`,
			"noDiscriminatorAndNoCardFields": `{"success":true,"returnType":"FINISHED","returnData":{"somethingElse":"x"}}`,
		} {
			if data := reqTransactionResponse(t, body).ReturnData; data != nil {
				t.Errorf("%s: returnData is %#v, want nil", name, data)
			}
		}
	})

	t.Run("a transaction response exposes the outcome", func(t *testing.T) {
		extra := jsonx.NewObject()
		extra.Set("remainingAmount", "5")
		redirect := TransactionResponse{
			Success: true, UUID: "uuid", PurchaseID: "pid", ReturnType: ReturnRedirect, RedirectType: RedirectIframe,
			RedirectURL: "https://pay.example", PaymentMethod: "Creditcard", ExtraData: extra,
		}

		reqCheck(t, "redirect IsRedirect", redirect.IsRedirect(), true)
		reqCheck(t, "redirect IsError", redirect.IsError(), false)
		remaining, ok := redirect.RemainingAmount()
		reqCheck(t, "remainingAmount present", ok, true)
		reqCheck(t, "remainingAmount", remaining, "5")
		reqCheck(t, "redirect errors", len(redirect.Errors), 0)

		failed := TransactionResponse{
			Success: false, UUID: "uuid", PurchaseID: "pid", ReturnType: ReturnError,
			Errors: []TransactionError{{ErrorMessage: "Request failed", ErrorCode: 1000, AdapterMessage: "Invalid parameters given", AdapterCode: "1234"}},
		}

		reqCheck(t, "failed IsError", failed.IsError(), true)
		reqCheck(t, "failed IsRedirect", failed.IsRedirect(), false)
		_, ok = failed.RemainingAmount()
		reqCheck(t, "failed remainingAmount present", ok, false)
		reqCheck(t, "failed errors", len(failed.Errors), 1)

		pendingButUnsuccessful := TransactionResponse{Success: false, UUID: "uuid", PurchaseID: "pid", ReturnType: ReturnPending}
		reqCheck(t, "pending but unsuccessful IsError", pendingButUnsuccessful.IsError(), true)
	})

	t.Run("a redirect result carries what the caller must persist", func(t *testing.T) {
		response := TransactionResponse{
			Success: true, UUID: "uuid-1", PurchaseID: "purchase-1", ReturnType: ReturnRedirect,
			RedirectType: RedirectIframe, RedirectURL: "https://pay.example/x", PaymentMethod: "Creditcard",
		}

		result, err := NewRedirectResult(response)

		if err != nil {
			t.Fatalf("NewRedirectResult: %v", err)
		}
		reqCheck(t, "redirectUrl", result.RedirectURL, "https://pay.example/x")
		reqCheck(t, "uuid", result.UUID, "uuid-1")
		reqCheck(t, "purchaseId", result.PurchaseID, "purchase-1")
		reqCheck(t, "paymentMethod", result.PaymentMethod, "Creditcard")
		reqCheck(t, "IsIframe", result.IsIframe(), true)
		reqCheck(t, "full page IsIframe", RedirectResult{UUID: "u", RedirectType: RedirectFullPage}.IsIframe(), false)
		_, err = NewRedirectResult(TransactionResponse{RedirectType: RedirectIframe})
		reqRefused(t, err, "redirectUrl")
	})

	t.Run("amount validation passes null through", func(t *testing.T) {
		if err := requireValidAmount(nil, "amount"); err != nil {
			t.Errorf("a nil amount is refused: %v", err)
		}
		reqCheck(t, "MaxAmountScale", MaxAmountScale, 3)
	})

	t.Run("three d secure data carries the optional frictionless fields", func(t *testing.T) {
		data := ThreeDSecureData{
			ThreeDSecure: ThreeDSMandatory, SchemeID: "CB", Channel: "02", AuthenticationIndicator: "01",
			CardholderAuthenticationMethod: "03", CardholderAuthenticationDateTime: "2020-01-01 12:00",
		}

		reqContains(t, reqWrite(t, data),
			`"3dsecure":"MANDATORY"`,
			`"schemeId":"CB"`,
			`"channel":"02"`,
			`"authenticationIndicator":"01"`,
			`"cardholderAuthenticationMethod":"03"`,
			`"cardholderAuthenticationDateTime":"2020-01-01 12:00"`)
	})
}

// TestPayByLink covers pay-by-link, and the one place the two published sources describe different objects.
func TestPayByLink(t *testing.T) {
	t.Run("the request matches both sources", func(t *testing.T) {
		reqEqual(t, "false, 5", reqWrite(t, PayByLink{SendByEmail: reqBool(false), ExpirationInMinute: reqInt(5)}),
			`{"sendByEmail":false,"expirationInMinute":5}`)
		reqEqual(t, "by email", reqWrite(t, reqOK(NewPayByLinkByEmail(nil))), `{"sendByEmail":true}`)
		reqEqual(t, "empty", reqWrite(t, PayByLink{}), `{}`)
		_, err := NewPayByLinkWithoutEmail(reqInt(0))
		reqRefused(t, err, "expirationInMinute")
	})

	t.Run("payByLinkData is modelled as the prose docs publish it, not as the stale schema declares it", func(t *testing.T) {
		// The OpenAPI schema says {payByLink, sendViaEmail} booleans; the prose documentation's own table and
		// example say {expiresAt, cancelUrl}. Only the latter carries anything the caller does not already know,
		// and a connector still sending the schema's shape simply reads empty.
		prose := `{"success":true,"transactionStatus":"PENDING","uuid":"u-1",
			"payByLinkData":{"expiresAt":"2023-08-21 14:13:02 UTC",
			                 "cancelUrl":"https://gateway.ixopay.com/api/v3/payByLink/6ba2b0e0d02ac342cc41/cancel"}}`
		asDeclared := `{"success":true,"transactionStatus":"PENDING","uuid":"u-1",
			"payByLinkData":{"payByLink":true,"sendViaEmail":false}}`

		data := reqStatusResponse(t, prose).PayByLinkData
		if data == nil {
			t.Fatal("payByLinkData is nil")
		}
		reqCheck(t, "expiresAt", data.ExpiresAt, "2023-08-21 14:13:02 UTC")
		reqCheck(t, "cancelUrl", data.CancelURL,
			"https://gateway.ixopay.com/api/v3/payByLink/6ba2b0e0d02ac342cc41/cancel")

		stale := reqStatusResponse(t, asDeclared).PayByLinkData
		if stale == nil {
			t.Fatal("stale payByLinkData is nil")
		}
		reqCheck(t, "stale expiresAt", stale.ExpiresAt, "")
		reqCheck(t, "stale cancelUrl", stale.CancelURL, "")
	})

	t.Run("a status response carries schedules as a map, not as the single scheduleData a callback sends", func(t *testing.T) {
		body := `{"success":true,"transactionStatus":"FINISHED","uuid":"u-1",
			"schedules":{"SC-1":{"scheduleId":"SC-1","scheduleStatus":"ACTIVE",
			                     "scheduledAt":"2026-04-14T09:00:00+00:00"}}}`

		response := reqStatusResponse(t, body)

		reqCheck(t, "schedule count", len(response.Schedules), 1)
		schedule, ok := response.Schedules["SC-1"]
		reqCheck(t, "SC-1 present", ok, true)
		reqCheck(t, "scheduleStatus", schedule.ScheduleStatus, ScheduleActive)
		reqCheck(t, "no schedules", len(reqStatusResponse(t, `{"success":true}`).Schedules), 0)
	})
}

// TestScheduleModel covers the schedule vocabulary, against the specification's own examples including their
// contradictions.
func TestScheduleModel(t *testing.T) {
	t.Run("NON-EXISTING parses, though the ScheduleStatus enum does not declare it", func(t *testing.T) {
		// The /schedule/{apiKey}/start success example answers oldStatus: NON-EXISTING, a value the spec's own
		// ScheduleStatus enum omits. Degrading it to UNKNOWN would lose the one thing the field says: that this
		// schedule did not exist until this call.
		reqCheck(t, "parse", ParseScheduleStatus("NON-EXISTING"), ScheduleNonExisting)
		reqCheck(t, "wire", ScheduleNonExisting.Wire(), "NON-EXISTING")
	})

	t.Run("schedule status degrades for anything else", func(t *testing.T) {
		reqCheck(t, "ACTIVE", ParseScheduleStatus("ACTIVE"), ScheduleActive)
		reqCheck(t, "paused", ParseScheduleStatus("paused"), SchedulePaused)
		reqCheck(t, "CANCELLED", ParseScheduleStatus("CANCELLED"), ScheduleCancelled)
		reqCheck(t, "ERROR", ParseScheduleStatus("ERROR"), ScheduleError)
		reqCheck(t, "CREATE-PENDING", ParseScheduleStatus("CREATE-PENDING"), ScheduleCreatePending)
		reqCheck(t, "SUSPENDED-BY-ISSUER", ParseScheduleStatus("SUSPENDED-BY-ISSUER"), ScheduleUnknown)
		reqCheck(t, "empty", ParseScheduleStatus(""), ScheduleUnknown)
		reqCheck(t, "CREATE-PENDING wire", ScheduleCreatePending.Wire(), "CREATE-PENDING")
	})

	t.Run("period unit has four values and degrades", func(t *testing.T) {
		reqCheck(t, "MONTH", ParseSchedulePeriodUnit("MONTH"), PeriodUnitMonth)
		reqCheck(t, "day", ParseSchedulePeriodUnit("day"), PeriodUnitDay)
		reqCheck(t, "WEEK", ParseSchedulePeriodUnit("WEEK"), PeriodUnitWeek)
		reqCheck(t, "YEAR", ParseSchedulePeriodUnit("YEAR"), PeriodUnitYear)
		reqCheck(t, "HOUR", ParseSchedulePeriodUnit("HOUR"), PeriodUnitUnknown)
		reqCheck(t, "empty", ParseSchedulePeriodUnit(""), PeriodUnitUnknown)
		reqCheck(t, "YEAR wire", PeriodUnitYear.Wire(), "YEAR")
	})

	t.Run("the error path parses, though the declared schema forbids its fields", func(t *testing.T) {
		response := reqScheduleFixture(t, "schedule-error-7070.json")

		reqCheck(t, "success", response.Success, false)
		reqCheck(t, "IsError", response.IsError(), true)
		if response.ErrorCode == nil {
			t.Fatal("errorCode is nil")
		}
		reqCheck(t, "errorCode", *response.ErrorCode, 7070)
		reqCheck(t, "errorMessage", response.ErrorMessage,
			"Schedule status does not allow this operation")
		reqCheck(t, "oldStatus", response.OldStatus, SchedulePaused)
		reqCheck(t, "newStatus", response.NewStatus, SchedulePaused)
	})

	t.Run("registrationUuid is read although the schema names the field registrationId", func(t *testing.T) {
		fromExample := reqScheduleFixture(t, "schedule-start-success.json")

		reqCheck(t, "registrationUuid", fromExample.RegistrationUUID, "b28d4e6f10c3a597e2d4")
		reqCheck(t, "registrationId", fromExample.RegistrationID, "")
		registration, ok := fromExample.Registration()
		reqCheck(t, "registration present", ok, true)
		reqCheck(t, "registration", registration, "b28d4e6f10c3a597e2d4")
		reqCheck(t, "oldStatus", fromExample.OldStatus, ScheduleNonExisting)
		reqCheck(t, "newStatus", fromExample.NewStatus, ScheduleActive)
		reqCheck(t, "scheduledAt", fromExample.ScheduledAt, "2026-04-14T09:00:00+00:00")

		asDeclared := ScheduleResponse{Success: true, ScheduleID: "SC-1", RegistrationID: "REG-1",
			OldStatus: ScheduleActive, NewStatus: ScheduleActive}
		registration, ok = asDeclared.Registration()
		reqCheck(t, "declared registration present", ok, true)
		reqCheck(t, "declared registration", registration, "REG-1")

		_, ok = ScheduleResponse{Success: true, ScheduleID: "SC-1"}.Registration()
		reqCheck(t, "neither present", ok, false)
	})

	t.Run("pause and cancel answer without a scheduledAt", func(t *testing.T) {
		paused := reqScheduleFixture(t, "schedule-paused.json")
		cancelled := reqScheduleFixture(t, "schedule-cancelled.json")
		continued := reqScheduleFixture(t, "schedule-continued.json")

		reqCheck(t, "paused newStatus", paused.NewStatus, SchedulePaused)
		reqCheck(t, "paused scheduledAt", paused.ScheduledAt, "")
		reqCheck(t, "cancelled newStatus", cancelled.NewStatus, ScheduleCancelled)
		reqCheck(t, "continued scheduledAt", continued.ScheduledAt, "2026-04-20T08:41:37+00:00")
		failed := reqScheduleFixture(t, "schedule-error-7040.json")
		if failed.ErrorCode == nil {
			t.Fatal("errorCode is nil")
		}
		reqCheck(t, "7040", *failed.ErrorCode, 7040)
	})

	t.Run("start schedule serialises the documented example body", func(t *testing.T) {
		request := reqOK(NewStartScheduleRequestBuilder("b28d4e6f10c3a597e2d4").
			Every(6, PeriodUnitMonth, reqDec("9.99"), "EUR").
			StartDateTime("2026-04-14T01:00:00+00:00").
			MerchantMetaData("plan=basic").
			CallbackURL("https://example.com/callback").
			Build())

		reqContains(t, reqWrite(t, request),
			`"registrationUuid":"b28d4e6f10c3a597e2d4"`,
			`"amount":"9.99"`,
			`"currency":"EUR"`,
			`"periodLength":6`,
			`"periodUnit":"MONTH"`,
			`"startDateTime":"2026-04-14T01:00:00+00:00"`,
			`"merchantMetaData":"plan=basic"`,
			`"callbackUrl":"https://example.com/callback"`)
	})

	t.Run("an update body carries only what is being changed", func(t *testing.T) {
		reqEqual(t, "amount only", reqWrite(t, reqOK(UpdateScheduleRequestOfAmount(reqDec("9.99")))),
			`{"amount":"9.99"}`)

		full := reqOK(NewUpdateScheduleRequestBuilder().
			RegistrationUUID("b28d4e6f10c3a597e2d4").
			Amount(reqDec("19.99")).Currency("EUR").
			PeriodLength(1).PeriodUnit(PeriodUnitYear).
			StartDateTime("2020-01-01T00:00:00+00:00").
			MerchantMetaData("m").CallbackURL("https://example.com/cb").
			Build())

		reqContains(t, reqWrite(t, full),
			`"periodUnit":"YEAR"`,
			`"registrationUuid":"b28d4e6f10c3a597e2d4"`,
			`"callbackUrl":"https://example.com/cb"`,
			`"merchantMetaData":"m"`,
			`"startDateTime":"2020-01-01T00:00:00+00:00"`)
	})

	t.Run("requests reject what the gateway would reject at a distance", func(t *testing.T) {
		_, err := NewStartScheduleRequestBuilder(" ").Build()
		reqRefused(t, err, "registrationUuid")
		_, err = NewStartScheduleRequestBuilder("reg").Amount(reqDec("1.00001")).Build()
		reqRefused(t, err, "amount")
		_, err = UpdateScheduleRequestOfAmount(reqDec("1.00001"))
		reqRefused(t, err, "amount")
		_, err = NewContinueScheduleRequest("")
		reqRefused(t, err, "continueDateTime")
	})

	t.Run("continue schedule carries only its date", func(t *testing.T) {
		reqEqual(t, "body", reqWrite(t, reqOK(NewContinueScheduleRequest("2026-04-14T01:00:00+00:00"))),
			`{"continueDateTime":"2026-04-14T01:00:00+00:00"}`)
	})

	t.Run("the embedded Schedule requires the amount and cadence the standalone request may omit", func(t *testing.T) {
		schedule := reqOK(ScheduleEvery(1, PeriodUnitMonth, reqDec("9.99"), "EUR")).
			StartingAt("2026-04-14T01:00:00+00:00").
			WithCallbackURL("https://example.com/callback").
			WithMerchantMetaData("m")

		reqContains(t, reqWrite(t, schedule),
			`"amount":"9.99"`,
			`"periodLength":1`,
			`"periodUnit":"MONTH"`,
			`"startDateTime":"2026-04-14T01:00:00+00:00"`,
			`"callbackUrl":"https://example.com/callback"`,
			`"merchantMetaData":"m"`)

		one := reqDec("1")
		reqRefused(t, Schedule{Amount: one, Currency: "EUR", PeriodLength: reqInt(1)}.Validate(), "periodUnit")
		reqRefused(t, Schedule{Amount: one, Currency: "EUR", PeriodUnit: PeriodUnitDay}.Validate(), "periodLength")
		_, err := ScheduleEvery(1, PeriodUnitMonth, one, "")
		reqRefused(t, err, "currency")
		_, err = ScheduleEvery(-1, PeriodUnitMonth, one, "EUR")
		reqRefused(t, err, "periodLength")
		_, err = ScheduleEvery(1, PeriodUnitMonth, reqDec("1.00001"), "EUR")
		reqRefused(t, err, "amount")

		// Java's first case, Schedule.every with a null amount, has no Go counterpart: Amount is a value.
	})

	t.Run("a schedule starting copy leaves the original alone", func(t *testing.T) {
		original := reqOK(ScheduleEvery(1, PeriodUnitDay, reqDec("1"), "EUR"))

		_ = original.StartingAt("2030-01-01T00:00:00+00:00").WithCallbackURL("https://cb").WithMerchantMetaData("m")

		reqCheck(t, "startDateTime", original.StartDateTime, "")
		reqCheck(t, "callbackUrl", original.CallbackURL, "")
		reqCheck(t, "merchantMetaData", original.MerchantMetaData, "")
	})

	t.Run("scheduleData reads off a transaction response", func(t *testing.T) {
		body := `{
			"success": true,
			"uuid": "7f3c91e2a4d05b8e6c15",
			"returnType": "FINISHED",
			"scheduleData": {
				"scheduleId": "SC-7d2f-41a0-9c6e-b815-03fa-5e27",
				"scheduleStatus": "ACTIVE",
				"scheduledAt": "2026-04-14T09:00:00+00:00",
				"merchantMetaData": "plan=basic"
			}
		}`

		data := reqTransactionResponse(t, body).ScheduleData

		if data == nil {
			t.Fatal("scheduleData is nil")
		}
		reqCheck(t, "scheduleId", data.ScheduleID, "SC-7d2f-41a0-9c6e-b815-03fa-5e27")
		reqCheck(t, "scheduleStatus", data.ScheduleStatus, ScheduleActive)
		reqCheck(t, "scheduledAt", data.ScheduledAt, "2026-04-14T09:00:00+00:00")
		reqCheck(t, "merchantMetaData", data.MerchantMetaData, "plan=basic")
	})
}

// TestRequestBuilders drives every setter, and checks that a builder produces the body the equivalent struct
// literal does.
func TestRequestBuilders(t *testing.T) {
	five := reqDec("5.00")

	t.Run("a payment request built setter by setter", func(t *testing.T) {
		built := reqOK(NewPaymentRequestBuilder("tx-1", reqDec("10.00"), "EUR").
			SurchargeAmount(reqDec("0.50")).CaptureInMinutes("30").AdditionalID1("a1").AdditionalID2("a2").
			ExtraData(reqExtra()).MerchantMetaData("meta").ReferenceUUID("ref-uuid").
			SuccessURL("https://s").CancelURL("https://c").ErrorURL("https://e").CallbackURL("https://cb").
			TransactionToken("tok").Description("desc").WithRegister(true).
			TransactionIndicator(IndicatorRecurring).Customer(Customer{FirstName: "Ada"}).
			ThreeDSecureData(NewThreeDSecureData(ThreeDSMandatory)).
			Schedule(reqOK(ScheduleEvery(1, PeriodUnitMonth, five, "EUR"))).
			PayByLink(reqOK(NewPayByLinkByEmail(reqInt(30)))).
			Language("en").IncludeTracing(false).Build())
		literal := PaymentRequest{
			MerchantTransactionID: "tx-1", Amount: reqDec("10.00"), Currency: "EUR",
			SurchargeAmount: new(reqDec("0.50")), CaptureInMinutes: "30", AdditionalID1: "a1", AdditionalID2: "a2",
			ExtraData: reqExtra(), MerchantMetaData: "meta", ReferenceUUID: "ref-uuid", SuccessURL: "https://s",
			CancelURL: "https://c", ErrorURL: "https://e", CallbackURL: "https://cb", TransactionToken: "tok",
			Description: "desc", WithRegister: reqBool(true), TransactionIndicator: IndicatorRecurring,
			Customer:         &Customer{FirstName: "Ada"},
			ThreeDSecureData: new(NewThreeDSecureData(ThreeDSMandatory)),
			Schedule:         new(reqOK(ScheduleEvery(1, PeriodUnitMonth, five, "EUR"))),
			PayByLink:        new(reqOK(NewPayByLinkByEmail(reqInt(30)))),
			Language:         "en", IncludeTracing: reqBool(false),
		}

		reqEqual(t, "body", reqWrite(t, built), reqWrite(t, literal))
	})

	t.Run("a register request built setter by setter", func(t *testing.T) {
		built := reqOK(NewRegisterRequestBuilder("tx").
			AdditionalID1("a1").AdditionalID2("a2").ExtraData(reqExtra()).MerchantMetaData("meta").
			SuccessURL("https://s").CancelURL("https://c").ErrorURL("https://e").CallbackURL("https://cb").
			TransactionToken("tok").Description("desc").Customer(Customer{Email: "a@b.c"}).
			ThreeDSecureData(NewThreeDSecureData(ThreeDSOff)).
			Schedule(reqOK(ScheduleEvery(2, PeriodUnitWeek, five, "EUR"))).
			PayByLink(reqOK(NewPayByLinkByEmail(reqInt(5)))).Language("de").Build())

		reqEqual(t, "body", reqWrite(t, built),
			`{"merchantTransactionId":"tx","additionalId1":"a1","additionalId2":"a2",`+
				`"extraData":{"k":"v"},"merchantMetaData":"meta","successUrl":"https://s",`+
				`"cancelUrl":"https://c","errorUrl":"https://e","callbackUrl":"https://cb",`+
				`"transactionToken":"tok","description":"desc",`+
				`"customer":{"email":"a@b.c"},"threeDSecureData":{"3dsecure":"OFF"},`+
				`"schedule":{"amount":"5.00","currency":"EUR","periodLength":2,`+
				`"periodUnit":"WEEK"},`+
				`"payByLink":{"sendByEmail":true,"expirationInMinute":5},"language":"de"}`)
	})

	t.Run("an incremental authorization built setter by setter", func(t *testing.T) {
		built := reqOK(NewIncrementalAuthorizationRequestBuilder("tx", "ref", five, "EUR").
			AdditionalID1("a1").AdditionalID2("a2").ReferenceSchemeLifecycleIdentifier("lifecycle").
			ExtraData(reqExtra()).MerchantMetaData("meta").
			SuccessURL("https://s").CancelURL("https://c").ErrorURL("https://e").CallbackURL("https://cb").
			Description("desc").TransactionIndicator(IndicatorRecurring).Language("fr").Build())
		viaRedirectURLs := reqOK(NewIncrementalAuthorizationRequestBuilder("tx", "ref", five, "EUR").
			AdditionalID1("a1").AdditionalID2("a2").ReferenceSchemeLifecycleIdentifier("lifecycle").
			ExtraData(reqExtra()).MerchantMetaData("meta").
			RedirectURLs("https://s", "https://c", "https://e", "https://cb").
			Description("desc").TransactionIndicator(IndicatorRecurring).Language("fr").Build())

		reqEqual(t, "body", reqWrite(t, built),
			`{"merchantTransactionId":"tx","referenceUuid":"ref","amount":"5.00",`+
				`"currency":"EUR","additionalId1":"a1","additionalId2":"a2",`+
				`"referenceSchemeLifecycleIdentifier":"lifecycle","extraData":{"k":"v"},`+
				`"merchantMetaData":"meta","successUrl":"https://s","cancelUrl":"https://c",`+
				`"errorUrl":"https://e","callbackUrl":"https://cb","description":"desc",`+
				`"transactionIndicator":"RECURRING","language":"fr"}`)
		reqEqual(t, "redirectUrls", reqWrite(t, viaRedirectURLs), reqWrite(t, built))
		plain := reqOK(NewIncrementalAuthorizationRequest("tx", "ref", five, "EUR"))
		reqEqual(t, "plain", reqWrite(t, plain),
			`{"merchantTransactionId":"tx","referenceUuid":"ref","amount":"5.00","currency":"EUR"}`)
	})

	t.Run("a start schedule request built setter by setter", func(t *testing.T) {
		built := reqOK(NewStartScheduleRequestBuilder("reg").
			Amount(five).Currency("EUR").PeriodLength(3).PeriodUnit(PeriodUnitYear).
			StartDateTime("2030-01-01 00:00:00 UTC").MerchantMetaData("meta").CallbackURL("https://cb").Build())
		viaEvery := reqOK(NewStartScheduleRequestBuilder("reg").Every(3, PeriodUnitYear, five, "EUR").
			StartDateTime("2030-01-01 00:00:00 UTC").MerchantMetaData("meta").CallbackURL("https://cb").Build())

		reqEqual(t, "setters", reqWrite(t, built),
			`{"registrationUuid":"reg","amount":"5.00","currency":"EUR","periodLength":3,`+
				`"periodUnit":"YEAR","startDateTime":"2030-01-01 00:00:00 UTC",`+
				`"merchantMetaData":"meta","callbackUrl":"https://cb"}`)
		reqEqual(t, "every", reqWrite(t, viaEvery), reqWrite(t, built))
	})

	t.Run("an empty update schedule request changes nothing", func(t *testing.T) {
		reqEqual(t, "body", reqWrite(t, reqOK(NewUpdateScheduleRequestBuilder().Build())), `{}`)
	})
}

// TestRequestValidation checks the refusals a struct literal would otherwise sidestep, including those on the
// value types a request embeds, which Java applied when it constructed them.
func TestRequestValidation(t *testing.T) {
	one := reqDec("1")
	badSchedule := &Schedule{Amount: one, Currency: "EUR"}
	badPayByLink := &PayByLink{ExpirationInMinute: reqInt(0)}

	t.Run("an embedded schedule or pay-by-link is validated with its request", func(t *testing.T) {
		reqRefused(t, PaymentRequest{MerchantTransactionID: "tx", Amount: one, Currency: "EUR", Schedule: badSchedule}.Validate(),
			"periodLength")
		reqRefused(t, PaymentRequest{MerchantTransactionID: "tx", Amount: one, Currency: "EUR", PayByLink: badPayByLink}.Validate(),
			"expirationInMinute")
		reqRefused(t, RegisterRequest{MerchantTransactionID: "tx", Schedule: badSchedule}.Validate(), "periodLength")
		reqRefused(t, RegisterRequest{MerchantTransactionID: "tx", PayByLink: badPayByLink}.Validate(), "expirationInMinute")
		reqRefused(t, PayoutRequest{MerchantTransactionID: "tx", Amount: one, Currency: "EUR", ReferenceUUID: "ref", PayByLink: badPayByLink}.Validate(),
			"expirationInMinute")
	})

	t.Run("a schedule period unit of UNKNOWN is refused like an absent one", func(t *testing.T) {
		length := 1
		reqRefused(t, Schedule{Amount: one, Currency: "EUR", PeriodLength: &length, PeriodUnit: PeriodUnitUnknown}.Validate(),
			"periodUnit")
	})

	t.Run("the remaining mandatory fields are refused", func(t *testing.T) {
		tooPrecise := reqDec("1.00001")

		reqRefused(t, PaymentRequest{Amount: one, Currency: "EUR"}.Validate(), "merchantTransactionId")
		reqRefused(t, PaymentRequest{MerchantTransactionID: "tx", Amount: tooPrecise, Currency: "EUR"}.Validate(), "amount")
		reqRefused(t, PayoutRequest{MerchantTransactionID: "tx", Amount: tooPrecise, Currency: "EUR", ReferenceUUID: "ref"}.Validate(),
			"amount")
		reqRefused(t, RegisterRequest{}.Validate(), "merchantTransactionId")
		reqRefused(t, StartScheduleRequest{}.Validate(), "registrationUuid")
		_, err := NewIncrementalAuthorizationRequest("tx", "", one, "EUR")
		reqRefused(t, err, "referenceUuid")
		_, err = NewIncrementalAuthorizationRequestBuilder("tx", "ref", tooPrecise, "EUR").Build()
		reqRefused(t, err, "amount")
		_, err = NewIncrementalAuthorizationRequestBuilder("tx", "ref", one, "").Build()
		reqRefused(t, err, "currency")
		_, err = NewPayoutRequestToReference("tx", "", one, "EUR")
		reqRefused(t, err, "referenceUuid or transactionToken")
	})

	t.Run("a valid request of every type is accepted", func(t *testing.T) {
		for _, request := range []interface{ Validate() error }{
			PaymentRequest{MerchantTransactionID: "tx", Amount: one, Currency: "EUR"},
			CaptureRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: one, Currency: "EUR"},
			VoidRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref"},
			RefundRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: one, Currency: "EUR"},
			PayoutRequest{MerchantTransactionID: "tx", Amount: one, Currency: "EUR", ReferenceUUID: "ref"},
			RegisterRequest{MerchantTransactionID: "tx"},
			DeregisterRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref"},
			IncrementalAuthorizationRequest{MerchantTransactionID: "tx", ReferenceUUID: "ref", Amount: one, Currency: "EUR"},
			StartScheduleRequest{RegistrationUUID: "reg"},
			UpdateScheduleRequest{},
			ContinueScheduleRequest{ContinueDateTime: "2030-01-01T00:00:00+00:00"},
			OptionsRequest{},
		} {
			if err := request.Validate(); err != nil {
				t.Errorf("%T: %v", request, err)
			}
		}
	})
}
