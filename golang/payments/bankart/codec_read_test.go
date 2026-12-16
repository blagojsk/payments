package bankart

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
)

// The reading half of the codec, asserted on documents written out by hand. The Java generic Codec.read(body, type)
// has no Go counterpart: each test parses with jsonx and calls the reader for the type under test.

func respParse(t *testing.T, body string) *jsonx.Object {
	t.Helper()
	object, err := jsonx.ParseObject(body)
	if err != nil {
		t.Fatalf("test document does not parse: %v", err)
	}
	return object
}

func respTransaction(t *testing.T, body string) TransactionResponse {
	t.Helper()
	response, err := readTransactionResponse(respParse(t, body))
	if err != nil {
		t.Fatalf("readTransactionResponse(%s): %v", body, err)
	}
	return response
}

func respStatus(t *testing.T, body string) StatusResponse {
	t.Helper()
	response, err := readStatusResponse(respParse(t, body))
	if err != nil {
		t.Fatalf("readStatusResponse(%s): %v", body, err)
	}
	return response
}

func respSchedule(t *testing.T, body string) ScheduleResponse {
	t.Helper()
	response, err := readScheduleResponse(respParse(t, body))
	if err != nil {
		t.Fatalf("readScheduleResponse(%s): %v", body, err)
	}
	return response
}

func respOptions(t *testing.T, body string) OptionsResponse {
	t.Helper()
	response, err := readOptionsResponse(respParse(t, body))
	if err != nil {
		t.Fatalf("readOptionsResponse(%s): %v", body, err)
	}
	return response
}

func respNotification(t *testing.T, body string) Notification {
	t.Helper()
	notification, err := readNotification(respParse(t, body))
	if err != nil {
		t.Fatalf("readNotification(%s): %v", body, err)
	}
	return notification
}

// respReturnData reads the returnData of a transaction response built around returnDataJSON.
func respReturnData(t *testing.T, returnDataJSON string) ReturnData {
	t.Helper()
	return respTransaction(t, `{"returnData":`+returnDataJSON+`}`).ReturnData
}

// respShapeError fails unless err is a *jsonx.ShapeError whose message contains each of parts.
func respShapeError(t *testing.T, err error, parts ...string) {
	t.Helper()
	var shape *jsonx.ShapeError
	if !errors.As(err, &shape) {
		t.Fatalf("error %v (%T) is not a *jsonx.ShapeError", err, err)
	}
	for _, part := range parts {
		if !strings.Contains(shape.Message, part) {
			t.Errorf("shape error %q does not contain %q", shape.Message, part)
		}
	}
}

func respEqual[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func respDeepEqual(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

// respDecimal fails unless got is the decimal written want, at that scale.
func respDecimal(t *testing.T, what string, got *payments.Decimal, want string) {
	t.Helper()
	if got == nil {
		t.Errorf("%s is nil, want %s", what, want)
		return
	}
	if got.String() != want {
		t.Errorf("%s = %s, want %s", what, got.String(), want)
	}
}

func respNil(t *testing.T, what string, isNil bool) {
	t.Helper()
	if !isNil {
		t.Errorf("%s is not nil", what)
	}
}

func respInt(t *testing.T, what string, got *int, want int) {
	t.Helper()
	if got == nil {
		t.Errorf("%s is nil, want %d", what, want)
		return
	}
	if *got != want {
		t.Errorf("%s = %d, want %d", what, *got, want)
	}
}

// respExtra fails unless the pass-through object holds a decimal under key equal to want.
func respExtraDecimal(t *testing.T, extra *jsonx.Object, key, want string) {
	t.Helper()
	value, _ := extra.Get(key)
	got, ok := value.(payments.Decimal)
	if !ok || got.String() != want {
		t.Errorf("extraData[%q] = %#v, want decimal %s", key, value, want)
	}
}

func TestReadingResponses(t *testing.T) {
	t.Run("reads a transaction response with every field", func(t *testing.T) {
		response := respTransaction(t, `
			{"success":true,"uuid":"u1","purchaseId":"p1","returnType":"REDIRECT","redirectType":"3ds",
			 "redirectUrl":"https://r","redirectQRCode":"qr","htmlContent":"<b>","paymentDescriptor":"desc",
			 "paymentMethod":"Creditcard",
			 "returnData":{"_TYPE":"cardData","type":"visa","lastFourDigits":"1111"},
			 "scheduleData":{"scheduleId":"s1","scheduleStatus":"ACTIVE","scheduledAt":"2020-01-01",
			                 "merchantMetaData":"m"},
			 "extraData":{"remainingAmount":"5.00","n":1,"l":[true]},
			 "errors":[{"errorMessage":"bad","errorCode":"2016","adapterMessage":"am","adapterCode":"ac"},
			           {"errorMessage":"no code"}],
			 "someFieldAddedLater":{"anything":[1,2]}}`)

		respEqual(t, "Success", response.Success, true)
		respEqual(t, "UUID", response.UUID, "u1")
		respEqual(t, "PurchaseID", response.PurchaseID, "p1")
		respEqual(t, "ReturnType", response.ReturnType, ReturnRedirect)
		respEqual(t, "RedirectType", response.RedirectType, RedirectThreeDS)
		respEqual(t, "RedirectURL", response.RedirectURL, "https://r")
		respEqual(t, "RedirectQRCode", response.RedirectQRCode, "qr")
		respEqual(t, "HTMLContent", response.HTMLContent, "<b>")
		respEqual(t, "PaymentDescriptor", response.PaymentDescriptor, "desc")
		respEqual(t, "PaymentMethod", response.PaymentMethod, "Creditcard")
		card, ok := response.CardData()
		if !ok {
			t.Fatal("CardData() is absent")
		}
		respEqual(t, "card.LastFourDigits", card.LastFourDigits, "1111")
		if response.ScheduleData == nil {
			t.Fatal("ScheduleData is nil")
		}
		respEqual(t, "ScheduleStatus", response.ScheduleData.ScheduleStatus, ScheduleActive)
		respEqual(t, "ScheduleID", response.ScheduleData.ScheduleID, "s1")
		remaining, ok := response.RemainingAmount()
		respEqual(t, "RemainingAmount", remaining, "5.00")
		respEqual(t, "RemainingAmount present", ok, true)
		respExtraDecimal(t, response.ExtraData, "n", "1")
		list, _ := response.ExtraData.Get("l")
		respDeepEqual(t, "extraData[l]", list, []any{true})
		if len(response.Errors) != 2 {
			t.Fatalf("len(Errors) = %d, want 2", len(response.Errors))
		}
		respEqual(t, "Errors[0].ErrorCode", response.Errors[0].ErrorCode, 2016)
		respEqual(t, "Errors[0].AdapterCode", response.Errors[0].AdapterCode, "ac")
		respEqual(t, "Errors[1].ErrorCode", response.Errors[1].ErrorCode, 0)
		respEqual(t, "Errors[1].ErrorMessage", response.Errors[1].ErrorMessage, "no code")
	})

	t.Run("an empty object is an unsuccessful response with nothing in it", func(t *testing.T) {
		response := respTransaction(t, `{}`)

		respEqual(t, "Success", response.Success, false)
		respEqual(t, "UUID", response.UUID, "")
		respEqual(t, "ReturnType", response.ReturnType, ReturnType(""))
		respEqual(t, "ReturnData == nil", response.ReturnData == nil, true)
		respNil(t, "ScheduleData", response.ScheduleData == nil)
		respNil(t, "ExtraData", response.ExtraData == nil)
		respEqual(t, "len(Errors)", len(response.Errors), 0)
	})

	t.Run("an unknown enum value is unknown rather than a failure", func(t *testing.T) {
		response := respTransaction(t, `{"returnType":"SOMETHING_NEW","redirectType":"hologram"}`)

		respEqual(t, "ReturnType", response.ReturnType, ReturnUnknown)
		respEqual(t, "RedirectType", response.RedirectType, RedirectUnknown)
	})

	t.Run("reads a status response with every field", func(t *testing.T) {
		response := respStatus(t, `
			{"success":true,"transactionStatus":"SUCCESS","uuid":"u","referenceUuid":"r",
			 "merchantTransactionId":"m","purchaseId":"p","transactionType":"DEBIT","paymentMethod":"Visa",
			 "amount":"10.50","currency":"EUR",
			 "customer":{"firstName":"Ada","emailVerified":"false",
			             "extraData":{"a":1,"b":"x","c":true},
			             "paymentData":{"ibanData":{"iban":"DE00","bic":"B","mandateId":"M",
			                                        "mandateDate":"D"}}},
			 "returnData":{"creditcardData":{"type":"visa","lastFourDigits":"1111"}},
			 "schedules":{"abc":{"scheduleId":"s1","scheduleStatus":"PAUSED"},
			              "def":{"scheduleId":"s2","scheduleStatus":"CREATE-PENDING"}},
			 "payByLinkData":{"expiresAt":"E","cancelUrl":"C"},
			 "extraData":{"x":1},"merchantMetaData":"mm",
			 "errors":[{"message":"m","code":2016,"adapterMessage":"am","adapterCode":"ac"}]}`)

		respEqual(t, "Success", response.Success, true)
		respEqual(t, "TransactionStatus", response.TransactionStatus, "SUCCESS")
		respEqual(t, "UUID", response.UUID, "u")
		respEqual(t, "ReferenceUUID", response.ReferenceUUID, "r")
		respEqual(t, "MerchantTransactionID", response.MerchantTransactionID, "m")
		respEqual(t, "PurchaseID", response.PurchaseID, "p")
		respEqual(t, "TransactionType", response.TransactionType, TypeDebit)
		respEqual(t, "PaymentMethod", response.PaymentMethod, "Visa")
		respDecimal(t, "Amount", response.Amount, "10.50")
		respEqual(t, "Currency", response.Currency, "EUR")
		if response.Customer == nil {
			t.Fatal("Customer is nil")
		}
		respEqual(t, "Customer.FirstName", response.Customer.FirstName, "Ada")
		if response.Customer.EmailVerified == nil || *response.Customer.EmailVerified {
			t.Errorf("Customer.EmailVerified = %v, want false", response.Customer.EmailVerified)
		}
		respDeepEqual(t, "Customer.ExtraData", response.Customer.ExtraData,
			map[string]string{"a": "1", "b": "x", "c": "true"})
		if response.Customer.PaymentData == nil {
			t.Fatal("Customer.PaymentData is nil")
		}
		respDeepEqual(t, "IBANData", response.Customer.PaymentData.IBANData,
			&IbanData{IBAN: "DE00", BIC: "B", MandateID: "M", MandateDate: "D"})
		card, ok := response.CardData()
		respEqual(t, "CardData present", ok, true)
		respEqual(t, "card.Kind", card.Kind, "creditcardData")
		respEqual(t, "card.Brand", card.Brand, "visa")
		respEqual(t, "len(Schedules)", len(response.Schedules), 2)
		respEqual(t, "Schedules[abc].ScheduleID", response.Schedules["abc"].ScheduleID, "s1")
		respEqual(t, "Schedules[def].ScheduleStatus", response.Schedules["def"].ScheduleStatus, ScheduleCreatePending)
		if response.PayByLinkData == nil {
			t.Fatal("PayByLinkData is nil")
		}
		respEqual(t, "PayByLinkData.ExpiresAt", response.PayByLinkData.ExpiresAt, "E")
		respEqual(t, "PayByLinkData.CancelURL", response.PayByLinkData.CancelURL, "C")
		respExtraDecimal(t, response.ExtraData, "x", "1")
		respEqual(t, "MerchantMetaData", response.MerchantMetaData, "mm")
		if len(response.Errors) != 1 {
			t.Fatalf("len(Errors) = %d, want 1", len(response.Errors))
		}
		respEqual(t, "Errors[0].Code", response.Errors[0].Code, "2016")
		respEqual(t, "Errors[0].Message", response.Errors[0].Message, "m")
	})

	t.Run("a customer without payment data or with empty payment data", func(t *testing.T) {
		bare := respStatus(t, `{"customer":{"paymentData":{}}}`)
		none := respStatus(t, `{"customer":{}}`)

		if bare.Customer == nil || bare.Customer.PaymentData == nil {
			t.Fatal("empty paymentData is not an empty PaymentData")
		}
		respNil(t, "bare IBANData", bare.Customer.PaymentData.IBANData == nil)
		respNil(t, "none PaymentData", none.Customer.PaymentData == nil)
		respNil(t, "none EmailVerified", none.Customer.EmailVerified == nil)
		respNil(t, "none ExtraData", none.Customer.ExtraData == nil)
	})

	t.Run("a status response with no schedules or errors has empty collections", func(t *testing.T) {
		response := respStatus(t, `{"success":false}`)

		respEqual(t, "len(Schedules)", len(response.Schedules), 0)
		respEqual(t, "len(Errors)", len(response.Errors), 0)
		respNil(t, "Customer", response.Customer == nil)
		respNil(t, "PayByLinkData", response.PayByLinkData == nil)
	})

	t.Run("reads a schedule response", func(t *testing.T) {
		response := respSchedule(t, `
			{"success":true,"scheduleId":"s","registrationId":"rid","registrationUuid":"ruuid",
			 "oldStatus":"ACTIVE","newStatus":"CANCELLED","scheduledAt":"2030-01-01",
			 "merchantMetaData":"mm","errorMessage":"em","errorCode":"5"}`)

		respEqual(t, "Success", response.Success, true)
		respEqual(t, "ScheduleID", response.ScheduleID, "s")
		respEqual(t, "RegistrationID", response.RegistrationID, "rid")
		respEqual(t, "RegistrationUUID", response.RegistrationUUID, "ruuid")
		registration, ok := response.Registration()
		respEqual(t, "Registration", registration, "ruuid")
		respEqual(t, "Registration present", ok, true)
		respEqual(t, "OldStatus", response.OldStatus, ScheduleActive)
		respEqual(t, "NewStatus", response.NewStatus, ScheduleCancelled)
		respEqual(t, "ScheduledAt", response.ScheduledAt, "2030-01-01")
		respEqual(t, "MerchantMetaData", response.MerchantMetaData, "mm")
		respEqual(t, "ErrorMessage", response.ErrorMessage, "em")
		respInt(t, "ErrorCode", response.ErrorCode, 5)
	})

	t.Run("a schedule response naming only the schema field falls back to it", func(t *testing.T) {
		response := respSchedule(t, `{"registrationId":"rid"}`)

		respEqual(t, "Success", response.Success, false)
		registration, ok := response.Registration()
		respEqual(t, "Registration", registration, "rid")
		respEqual(t, "Registration present", ok, true)
		respEqual(t, "OldStatus", response.OldStatus, ScheduleStatus(""))
		respNil(t, "ErrorCode", response.ErrorCode == nil)
	})

	t.Run("a success flag of the wrong shape is an unreadable response", func(t *testing.T) {
		_, err := readTransactionResponse(respParse(t, `{"success":"maybe"}`))
		respShapeError(t, err, "success")
		_, err = readTransactionResponse(respParse(t, `{"errors":"nope"}`))
		respShapeError(t, err, "errors")
		_, err = readScheduleResponse(respParse(t, `{"errorCode":1.5}`))
		respShapeError(t, err, "errorCode")
		_, err = readTransactionResponse(respParse(t, `{"scheduleData":[]}`))
		respShapeError(t, err, "scheduleData")
	})

	t.Run("an error code that is not a number is an unreadable response", func(t *testing.T) {
		_, err := readTransactionResponse(respParse(t, `{"errors":[{"errorCode":"x"}]}`))
		respShapeError(t, err, "errorCode")
	})

	t.Run("malformed JSON and non-objects are syntax errors", func(t *testing.T) {
		for _, body := range []string{`{"success":`, `[]`} {
			_, err := jsonx.ParseObject(body)
			var syntax *jsonx.SyntaxError
			if !errors.As(err, &syntax) {
				t.Errorf("ParseObject(%q) error %v is not a *jsonx.SyntaxError", body, err)
			}
		}
	})

	t.Run("reads each supported type", func(t *testing.T) {
		respTransaction(t, `{"success":true}`)
		respStatus(t, `{"success":true}`)
		respSchedule(t, `{"success":true}`)
		respEqual(t, "options Success", respOptions(t, `{"success":true}`).Success, true)
		respEqual(t, "notification IsSuccess", respNotification(t, `{"result":"OK"}`).IsSuccess(), true)
	})

	t.Run("reads from an already parsed object", func(t *testing.T) {
		object := respParse(t, `{"success":true,"uuid":"u"}`)

		transaction, err := readTransactionResponse(object)
		respEqual(t, "transaction error", err, nil)
		respEqual(t, "transaction UUID", transaction.UUID, "u")
		status, err := readStatusResponse(object)
		respEqual(t, "status error", err, nil)
		respEqual(t, "status UUID", status.UUID, "u")
		schedule, err := readScheduleResponse(object)
		respEqual(t, "schedule error", err, nil)
		respEqual(t, "schedule Success", schedule.Success, true)
		options, err := readOptionsResponse(object)
		respEqual(t, "options error", err, nil)
		respEqual(t, "options Success", options.Success, true)
		notification, err := readNotification(object)
		respEqual(t, "notification error", err, nil)
		respEqual(t, "notification UUID", notification.UUID, "u")
	})

	t.Run("a nil object reads as an empty document", func(t *testing.T) {
		response, err := readTransactionResponse(nil)

		respEqual(t, "error", err, nil)
		respEqual(t, "Success", response.Success, false)
	})
}

func TestReadingOptions(t *testing.T) {
	t.Run("an array of key and value objects", func(t *testing.T) {
		got := respOptions(t, `{"success":true,"options":[{"key":"a","value":"A"},
			{"key":"b","value":1.50},{"key":"c","value":true},{"key":"d"}]}`).Options

		respDeepEqual(t, "Options", got, []Option{{"a", "A"}, {"b", "1.50"}, {"c", "true"}, {"d", ""}})
	})

	t.Run("a map of key to value is read in document order, as the endpoint's own example sends it", func(t *testing.T) {
		got := respOptions(t, `{"options":{"z":"Zed","a":2,"t":false,"nil":null}}`).Options

		respDeepEqual(t, "Options", got, []Option{{"z", "Zed"}, {"a", "2"}, {"t", "false"}, {"nil", ""}})
	})

	t.Run("an entry that is not an object becomes an empty option rather than a failed lookup", func(t *testing.T) {
		got := respOptions(t, `{"options":["x",5,null,[1],{"key":"k","value":"v"}]}`).Options

		respDeepEqual(t, "Options", got, []Option{{}, {}, {}, {}, {"k", "v"}})
	})

	t.Run("a nested value reads as an empty string, in both layouts", func(t *testing.T) {
		array := respOptions(t, `{"options":[{"key":"a","value":{"x":1}},{"key":{"y":2},"value":[1]}]}`).Options
		object := respOptions(t, `{"options":{"a":{"x":1},"b":[1]}}`).Options

		respDeepEqual(t, "array Options", array, []Option{{"a", ""}, {"", ""}})
		respDeepEqual(t, "object Options", object, []Option{{"a", ""}, {"b", ""}})
	})

	t.Run("anything else is no options", func(t *testing.T) {
		for _, body := range []string{
			`{"options":"nope"}`, `{"options":5}`, `{"options":null}`, `{}`, `{"options":[]}`, `{"options":{}}`,
		} {
			if got := respOptions(t, body).Options; len(got) != 0 {
				t.Errorf("%s: Options = %#v, want none", body, got)
			}
		}
	})

	t.Run("error fields", func(t *testing.T) {
		response := respOptions(t, `{"success":false,"error":"E","errorMessage":"EM"}`)

		respEqual(t, "Success", response.Success, false)
		respEqual(t, "Error", response.Error, "E")
		respEqual(t, "ErrorMessage", response.ErrorMessage, "EM")
		failure, ok := response.Failure()
		respEqual(t, "Failure", failure, "EM")
		respEqual(t, "Failure present", ok, true)
	})

	t.Run("the failure falls back to error, and is absent when neither arrived", func(t *testing.T) {
		failure, ok := respOptions(t, `{"error":"E"}`).Failure()
		respEqual(t, "Failure", failure, "E")
		respEqual(t, "Failure present", ok, true)
		_, ok = respOptions(t, `{}`).Failure()
		respEqual(t, "Failure present when absent", ok, false)
	})
}

func TestReadingReturnData(t *testing.T) {
	t.Run("flat card data", func(t *testing.T) {
		data := respReturnData(t, `
			{"_TYPE":"cardData","type":"visa","cardHolder":"A B","expiryMonth":"12","expiryYear":"2030",
			 "binDigits":"411111","firstSixDigits":"411111","lastFourDigits":"1111","fingerprint":"fp",
			 "threeDSecure":"OK","binBrand":"VISA","binBank":"Bank","binType":"CREDIT","binLevel":"GOLD",
			 "binCountry":"SI"}`)

		respEqual(t, "returnData", data, ReturnData(CardData{
			Kind: "cardData", Brand: "visa", CardHolder: "A B", ExpiryMonth: "12", ExpiryYear: "2030",
			BinDigits: "411111", FirstSixDigits: "411111", LastFourDigits: "1111", Fingerprint: "fp",
			ThreeDSecure: "OK", BinBrand: "VISA", BinBank: "Bank", BinType: "CREDIT", BinLevel: "GOLD",
			BinCountry: "SI",
		}))
	})

	t.Run("phone data", func(t *testing.T) {
		data := respReturnData(t, `{"_TYPE":"phoneData","phoneNumber":"+386","country":"SI","operator":"op"}`)

		respEqual(t, "returnData", data, ReturnData(ReturnPhoneData{
			Kind: "phoneData", PhoneNumber: "+386", Country: "SI", Operator: "op",
		}))
	})

	t.Run("iban data", func(t *testing.T) {
		data := respReturnData(t, `
			{"_TYPE":"ibanData","accountOwner":"Ada","iban":"DE89","bic":"COBA","mandateId":"M",
			 "mandateDate":"D","bankName":"BN","bankBranchName":"BB","country":"DE"}`)

		respEqual(t, "returnData", data, ReturnData(ReturnIbanData{
			Kind: "ibanData", AccountOwner: "Ada", IBAN: "DE89", BIC: "COBA", MandateID: "M", MandateDate: "D",
			BankName: "BN", BankBranchName: "BB", Country: "DE",
		}))
	})

	t.Run("wallet data", func(t *testing.T) {
		data := respReturnData(t, `{"_TYPE":"walletData","walletReferenceId":"w","walletOwner":"o","walletType":"t"}`)

		respEqual(t, "returnData", data, ReturnData(ReturnWalletData{
			Kind: "walletData", WalletReferenceID: "w", WalletOwner: "o", WalletType: "t",
		}))
	})

	t.Run("an unknown discriminator is nil rather than a guess", func(t *testing.T) {
		data := respReturnData(t, `{"_TYPE":"paypalData","lastFourDigits":"1111"}`)

		respEqual(t, "returnData == nil", data == nil, true)
	})

	t.Run("a nested card without its own type is given the key it arrived under", func(t *testing.T) {
		card, ok := respReturnData(t, `{"cardData":{"type":"visa","lastFourDigits":"1111"}}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "Kind", card.Kind, "cardData")
		respEqual(t, "Brand", card.Brand, "visa")
		card, ok = respReturnData(t, `{"creditcardData":{"type":"visa"}}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "Kind", card.Kind, "creditcardData")
	})

	t.Run("a nested card with its own type keeps it", func(t *testing.T) {
		card, ok := respReturnData(t, `{"creditcardData":{"_TYPE":"cardData","type":"mastercard"}}`).(CardData)

		respEqual(t, "is a card", ok, true)
		respEqual(t, "Kind", card.Kind, "cardData")
		respEqual(t, "Brand", card.Brand, "mastercard")
	})

	t.Run("a nested card wins over a flat discriminator", func(t *testing.T) {
		_, ok := respReturnData(t, `{"_TYPE":"phoneData","cardData":{"type":"visa"}}`).(CardData)

		respEqual(t, "is a card", ok, true)
	})

	t.Run("a wrapper that is not an object is skipped in favour of the next key", func(t *testing.T) {
		card, ok := respReturnData(t, `{"cardData":null,"creditcardData":{"lastFourDigits":"4242"}}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "Kind", card.Kind, "creditcardData")
		respEqual(t, "LastFourDigits", card.LastFourDigits, "4242")

		card, ok = respReturnData(t, `{"cardData":"x","lastFourDigits":"4242"}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "Kind", card.Kind, "")
		respEqual(t, "LastFourDigits", card.LastFourDigits, "4242")
	})

	t.Run("card-shaped fields with no type are read as a card", func(t *testing.T) {
		card, ok := respReturnData(t, `{"lastFourDigits":"1111","type":"visa"}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "Kind", card.Kind, "")
		respEqual(t, "Brand", card.Brand, "visa")

		card, ok = respReturnData(t, `{"cardHolder":"A B"}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "CardHolder", card.CardHolder, "A B")
	})

	t.Run("a discriminator that is not text does not select a variant; card-shaped fields still read", func(t *testing.T) {
		respEqual(t, "no card fields", respReturnData(t, `{"_TYPE":5}`) == nil, true)

		card, ok := respReturnData(t, `{"_TYPE":5,"lastFourDigits":"1111"}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "Kind", card.Kind, "5")
	})

	t.Run("nothing recognisable is nil", func(t *testing.T) {
		respEqual(t, "empty object", respReturnData(t, `{}`) == nil, true)
		respEqual(t, "unrelated fields", respReturnData(t, `{"foo":1,"bar":[2]}`) == nil, true)
	})

	t.Run("a returnData that is not an object is read as absent, not as an unreadable response", func(t *testing.T) {
		for _, value := range []string{`"text"`, `[]`, `[{"_TYPE":"cardData"}]`, `5`, `true`, `null`} {
			t.Run("returnData "+value, func(t *testing.T) {
				response, err := readTransactionResponse(respParse(t, `{"returnData":`+value+`}`))

				respEqual(t, "error", err, nil)
				respEqual(t, "returnData == nil", response.ReturnData == nil, true)
			})
		}
	})

	t.Run("an absent returnData is nil", func(t *testing.T) {
		respEqual(t, "returnData == nil", respTransaction(t, `{}`).ReturnData == nil, true)
	})

	t.Run("a card field of the wrong shape is still an unreadable response", func(t *testing.T) {
		_, err := readTransactionResponse(respParse(t, `{"returnData":{"_TYPE":"cardData","lastFourDigits":{}}}`))

		respShapeError(t, err, "lastFourDigits")
	})

	t.Run("the card type is seen through the status and notification readers", func(t *testing.T) {
		body := `{"returnData":{"_TYPE":"cardData","lastFourDigits":"1111"}}`

		_, ok := respStatus(t, body).CardData()
		respEqual(t, "status card present", ok, true)
		_, ok = respNotification(t, body).CardData()
		respEqual(t, "notification card present", ok, true)
	})
}

func TestReadingNotifications(t *testing.T) {
	t.Run("reads every field", func(t *testing.T) {
		n := respNotification(t, `
			{"result":"ERROR","uuid":"u","merchantTransactionId":"m","purchaseId":"p",
			 "transactionType":"CHARGEBACK-REVERSAL","paymentMethod":"Visa","amount":"10.00","currency":"EUR",
			 "message":"msg","code":2016,"adapterMessage":"am","adapterCode":"ac",
			 "notificationSource":"ADAPTER","originalAmount":12.5,"originalCurrency":"USD",
			 "merchantMetaData":"mm","customer":{"email":"a@b.c"},
			 "returnData":{"_TYPE":"walletData","walletType":"t"},
			 "scheduleData":{"scheduleId":"s"},
			 "chargebackData":{"originalUuid":"o","originalMerchantTransactionId":"om","amount":"5.00",
			                   "currency":"EUR","reason":"r","chargebackDateTime":"cdt"},
			 "chargebackReversalData":{"originalUuid":"o2","originalMerchantTransactionId":"om2",
			                           "chargebackUuid":"cu","amount":5,"currency":"EUR","reason":"r2",
			                           "reversalDateTime":"rdt"},
			 "extraData":{"k":"v","n":1}}`)

		respEqual(t, "Result", n.Result, ResultError)
		respEqual(t, "UUID", n.UUID, "u")
		respEqual(t, "MerchantTransactionID", n.MerchantTransactionID, "m")
		respEqual(t, "PurchaseID", n.PurchaseID, "p")
		respEqual(t, "TransactionType", n.TransactionType, TypeChargebackReversal)
		respEqual(t, "PaymentMethod", n.PaymentMethod, "Visa")
		respDecimal(t, "Amount", n.Amount, "10.00")
		respEqual(t, "Currency", n.Currency, "EUR")
		respEqual(t, "Message", n.Message, "msg")
		respInt(t, "Code", n.Code, 2016)
		respEqual(t, "AdapterMessage", n.AdapterMessage, "am")
		respEqual(t, "AdapterCode", n.AdapterCode, "ac")
		respEqual(t, "NotificationSource", n.NotificationSource, "ADAPTER")
		respDecimal(t, "OriginalAmount", n.OriginalAmount, "12.5")
		respEqual(t, "OriginalCurrency", n.OriginalCurrency, "USD")
		respEqual(t, "MerchantMetaData", n.MerchantMetaData, "mm")
		if n.Customer == nil {
			t.Fatal("Customer is nil")
		}
		respEqual(t, "Customer.Email", n.Customer.Email, "a@b.c")
		respEqual(t, "ReturnData", n.ReturnData, ReturnData(ReturnWalletData{Kind: "walletData", WalletType: "t"}))
		if n.ScheduleData == nil {
			t.Fatal("ScheduleData is nil")
		}
		respEqual(t, "ScheduleData.ScheduleID", n.ScheduleData.ScheduleID, "s")
		if n.ChargebackData == nil || n.ChargebackReversalData == nil {
			t.Fatal("chargeback data is nil")
		}
		respEqual(t, "ChargebackData.OriginalUUID", n.ChargebackData.OriginalUUID, "o")
		respEqual(t, "ChargebackData.OriginalMerchantTransactionID", n.ChargebackData.OriginalMerchantTransactionID, "om")
		respDecimal(t, "ChargebackData.Amount", n.ChargebackData.Amount, "5.00")
		respEqual(t, "ChargebackData.Currency", n.ChargebackData.Currency, "EUR")
		respEqual(t, "ChargebackData.Reason", n.ChargebackData.Reason, "r")
		respEqual(t, "ChargebackData.ChargebackDateTime", n.ChargebackData.ChargebackDateTime, "cdt")
		respEqual(t, "Reversal.ChargebackUUID", n.ChargebackReversalData.ChargebackUUID, "cu")
		respDecimal(t, "Reversal.Amount", n.ChargebackReversalData.Amount, "5")
		respEqual(t, "Reversal.ReversalDateTime", n.ChargebackReversalData.ReversalDateTime, "rdt")
		respEqual(t, "Reversal.OriginalMerchantTransactionID", n.ChargebackReversalData.OriginalMerchantTransactionID, "om2")
		respEqual(t, "Reversal.Reason", n.ChargebackReversalData.Reason, "r2")
		respEqual(t, "Reversal.OriginalUUID", n.ChargebackReversalData.OriginalUUID, "o2")
		respEqual(t, "Reversal.Currency", n.ChargebackReversalData.Currency, "EUR")
		extraK, _ := n.Extra("k")
		respEqual(t, "Extra(k)", extraK, "v")
		extraN, _ := n.Extra("n")
		respEqual(t, "Extra(n)", extraN, "1")
		respEqual(t, "IsError", n.IsError(), true)
		respEqual(t, "IsScheduled", n.IsScheduled(), true)
	})

	t.Run("errorMessage and errorCode win over message and code when both arrive", func(t *testing.T) {
		n := respNotification(t, `{"errorMessage":"E","message":"M","errorCode":1,"code":2}`)

		respEqual(t, "Message", n.Message, "E")
		respInt(t, "Code", n.Code, 1)
	})

	t.Run("the prose names are read where the schema names are absent", func(t *testing.T) {
		n := respNotification(t, `{"message":"M","code":"2016"}`)

		respEqual(t, "Message", n.Message, "M")
		respInt(t, "Code", n.Code, 2016)
	})

	t.Run("message and code are chosen independently of each other", func(t *testing.T) {
		schemaMessageProseCode := respNotification(t, `{"errorMessage":"E","code":7}`)
		proseMessageSchemaCode := respNotification(t, `{"message":"M","errorCode":8}`)

		respEqual(t, "Message", schemaMessageProseCode.Message, "E")
		respInt(t, "Code", schemaMessageProseCode.Code, 7)
		respEqual(t, "Message", proseMessageSchemaCode.Message, "M")
		respInt(t, "Code", proseMessageSchemaCode.Code, 8)
	})

	t.Run("a schema error code of zero is still present", func(t *testing.T) {
		respInt(t, "Code", respNotification(t, `{"errorCode":0,"code":9}`).Code, 0)
	})

	t.Run("neither name leaves both empty", func(t *testing.T) {
		n := respNotification(t, `{"result":"OK"}`)

		respEqual(t, "Message", n.Message, "")
		respNil(t, "Code", n.Code == nil)
		respEqual(t, "IsSuccess", n.IsSuccess(), true)
		respNil(t, "Customer", n.Customer == nil)
		respEqual(t, "ReturnData == nil", n.ReturnData == nil, true)
		respNil(t, "ScheduleData", n.ScheduleData == nil)
		respNil(t, "ChargebackData", n.ChargebackData == nil)
		respNil(t, "ChargebackReversalData", n.ChargebackReversalData == nil)
		respNil(t, "ExtraData", n.ExtraData == nil)
		respEqual(t, "IsScheduled", n.IsScheduled(), false)
	})

	t.Run("an unknown result is unknown", func(t *testing.T) {
		respEqual(t, "SOMETHING", respNotification(t, `{"result":"SOMETHING"}`).Result, ResultUnknown)
		respEqual(t, "absent", respNotification(t, `{}`).Result, NotificationResult(""))
	})

	t.Run("a code that is not an integer is an unreadable callback", func(t *testing.T) {
		for body, key := range map[string]string{
			`{"code":"abc"}`:       "code",
			`{"errorCode":2.5}`:    "errorCode",
			`{"amount":"lots"}`:    "amount",
			`{"customer":"x"}`:     "customer",
			`{"extraData":[1]}`:    "extraData",
			`{"scheduleData":"x"}`: "scheduleData",
		} {
			_, err := readNotification(respParse(t, body))
			respShapeError(t, err, key)
		}
	})
}
