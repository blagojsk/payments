package bankart_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/blagojsk/payments/golang/internal/fixtures"
	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
)

// Every fixture here is synthetic, shaped like the API reference's notification examples, quirks included.

func respParseNotification(t *testing.T, body string) bankart.Notification {
	t.Helper()
	notification, err := bankart.ParseNotification([]byte(body))
	if err != nil {
		t.Fatalf("ParseNotification(%s): %v", body, err)
	}
	return notification
}

func respFixture(t *testing.T, name string) bankart.Notification {
	t.Helper()
	return respParseNotification(t, fixtures.Bankart(name))
}

func respWant[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func respWantDecimal(t *testing.T, what string, got *payments.Decimal, want string) {
	t.Helper()
	if got == nil || !got.Equal(payments.MustDecimal(want)) {
		t.Errorf("%s = %v, want %s", what, got, want)
	}
}

func respWantInt(t *testing.T, what string, got *int, want int) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("%s = %v, want %d", what, got, want)
	}
}

func respWantOptional(t *testing.T, what, got string, ok bool, want string) {
	t.Helper()
	if !ok || got != want {
		t.Errorf("%s = %q (present %v), want %q", what, got, ok, want)
	}
}

// respRefused fails unless err is a *bankart.NotificationError matching ErrBankart whose message contains part.
func respRefused(t *testing.T, err error, part string) *bankart.NotificationError {
	t.Helper()
	var refused *bankart.NotificationError
	if !errors.As(err, &refused) {
		t.Fatalf("error %v (%T) is not a *NotificationError", err, err)
	}
	if !errors.Is(err, bankart.ErrBankart) {
		t.Errorf("error %v does not match ErrBankart", err)
	}
	if !strings.Contains(refused.Message, part) {
		t.Errorf("message %q does not contain %q", refused.Message, part)
	}
	return refused
}

func TestParseNotification(t *testing.T) {
	t.Run("the acknowledgement is the literal string OK", func(t *testing.T) {
		respWant(t, "NotificationAcknowledgement", bankart.NotificationAcknowledgement, "OK")
	})

	t.Run("parses the success notification", func(t *testing.T) {
		n := respFixture(t, "notification-success.json")

		respWant(t, "Result", n.Result, bankart.ResultOK)
		respWant(t, "IsSuccess", n.IsSuccess(), true)
		respWant(t, "IsError", n.IsError(), false)
		respWant(t, "IsPending", n.IsPending(), false)
		respWant(t, "UUID", n.UUID, "7f3c91e2a4d05b8e6c15")
		respWant(t, "MerchantTransactionID", n.MerchantTransactionID, "2026-03-14-0007")
		respWant(t, "PurchaseID", n.PurchaseID, "20260321-7f3c91e2a4d05b8e6c15")
		respWant(t, "TransactionType", n.TransactionType, bankart.TypeDebit)
		respWant(t, "PaymentMethod", n.PaymentMethod, "DirectDebit")
		respWantDecimal(t, "Amount", n.Amount, "9.99")
		respWant(t, "Currency", n.Currency, "EUR")
		if n.Customer == nil {
			t.Fatal("Customer is nil")
		}
		respWant(t, "Customer.FirstName", n.Customer.FirstName, "Ana")
		card, ok := n.CardData()
		respWant(t, "CardData present", ok, true)
		respWant(t, "LastFourDigits", card.LastFourDigits, "1111")
		respWant(t, "BinBrand", card.BinBrand, "VISA")
		respWant(t, "Type()", card.Type(), "cardData")
		respWant(t, "Brand", card.Brand, "visa")
	})

	t.Run("emailVerified arrives as the string \"false\" in the docs' own example", func(t *testing.T) {
		n := respFixture(t, "notification-success.json")

		if n.Customer == nil || n.Customer.EmailVerified == nil || *n.Customer.EmailVerified {
			t.Errorf("Customer.EmailVerified = %v, want false", n.Customer)
		}
	})

	t.Run("parses the error notification", func(t *testing.T) {
		n := respFixture(t, "notification-error.json")

		respWant(t, "Result", n.Result, bankart.ResultError)
		respWant(t, "IsError", n.IsError(), true)
		respWant(t, "Message", n.Message, "STOLEN_CARD")
		// The field table types this as a number; the example sends a string. Both must read.
		respWantInt(t, "Code", n.Code, 2016)
		respWant(t, "AdapterMessage", n.AdapterMessage, "Declined by the issuer")
		respWant(t, "AdapterCode", n.AdapterCode, "1234")
	})

	// The OpenAPI Callback schema names the error fields errorMessage/errorCode and publishes no example, so the
	// bodies below are built from the schema's property names and types rather than copied from an example: the
	// one exception to this file's rule, and the reason it is inline.

	t.Run("the OpenAPI schema's errorMessage/errorCode read into Message/Code", func(t *testing.T) {
		n := respParseNotification(t, `
			{"result": "ERROR", "uuid": "7f3c91e2a4d05b8e6c15", "transactionType": "DEBIT",
			 "errorMessage": "STOLEN_CARD", "errorCode": 2016}`)

		respWant(t, "Message", n.Message, "STOLEN_CARD")
		respWantInt(t, "Code", n.Code, 2016)
	})

	t.Run("where both spellings arrive, the OpenAPI name wins and neither shape fails", func(t *testing.T) {
		n := respParseNotification(t, `
			{"result": "ERROR", "uuid": "7f3c91e2a4d05b8e6c15", "transactionType": "DEBIT",
			 "message": "prose", "code": "1", "errorMessage": "schema", "errorCode": 2}`)

		respWant(t, "Message", n.Message, "schema")
		respWantInt(t, "Code", n.Code, 2)
	})

	t.Run("absent error fields are empty", func(t *testing.T) {
		n := respFixture(t, "notification-success.json")

		respWant(t, "Message", n.Message, "")
		respWant(t, "Code == nil", n.Code == nil, true)
	})

	t.Run("parses the chargeback notification", func(t *testing.T) {
		n := respFixture(t, "notification-chargeback.json")

		respWant(t, "IsChargeback", n.IsChargeback(), true)
		respWant(t, "TransactionType", n.TransactionType, bankart.TypeChargeback)
		// The chargeback example sends amounts as JSON numbers where other examples send strings.
		respWantDecimal(t, "Amount", n.Amount, "9.99")
		chargeback := n.ChargebackData
		if chargeback == nil {
			t.Fatal("ChargebackData is nil")
		}
		respWant(t, "OriginalUUID", chargeback.OriginalUUID, "OrigTx7Q2mK9")
		respWant(t, "OriginalMerchantTransactionID", chargeback.OriginalMerchantTransactionID, "2026-03-14-0009")
		respWant(t, "Reason", chargeback.Reason, "Cardholder dispute")
		respWant(t, "ChargebackDateTime", chargeback.ChargebackDateTime, "2026-03-28T10:12:33Z")
		respWantDecimal(t, "chargeback Amount", chargeback.Amount, "9.99")
		respWant(t, "Currency", chargeback.Currency, "EUR")
	})

	t.Run("parses the chargeback reversal notification", func(t *testing.T) {
		n := respFixture(t, "notification-chargeback-reversal.json")

		respWant(t, "TransactionType", n.TransactionType, bankart.TypeChargebackReversal)
		respWant(t, "IsChargeback", n.IsChargeback(), false)
		reversal := n.ChargebackReversalData
		if reversal == nil {
			t.Fatal("ChargebackReversalData is nil")
		}
		respWant(t, "ChargebackUUID", reversal.ChargebackUUID, "Cbk5Wn8Rt3Lp0Z")
		respWant(t, "OriginalUUID", reversal.OriginalUUID, "OrigTx7Q2mK9")
		respWant(t, "OriginalMerchantTransactionID", reversal.OriginalMerchantTransactionID, "2026-03-14-0011")
		respWant(t, "Reason", reversal.Reason, "Dispute resolved")
		respWant(t, "ReversalDateTime", reversal.ReversalDateTime, "2026-04-03T11:47:05Z")
		respWantDecimal(t, "Amount", reversal.Amount, "9.99")
		respWant(t, "Currency", reversal.Currency, "EUR")
	})

	t.Run("parses the account updater notification", func(t *testing.T) {
		n := respFixture(t, "notification-account-updater.json")

		respWant(t, "TransactionType", n.TransactionType, bankart.TypeRegister)
		result, ok := n.Extra("lastCardUpdateResult")
		respWantOptional(t, "Extra(lastCardUpdateResult)", result, ok, "updated")
		date, ok := n.Extra("lastCardUpdateDate")
		respWantOptional(t, "Extra(lastCardUpdateDate)", date, ok, "2026-02-11")
		_, ok = n.Extra("absent")
		respWant(t, "Extra(absent) present", ok, false)
		card, ok := n.CardData()
		respWant(t, "CardData present", ok, true)
		respWant(t, "BinBrand", card.BinBrand, "MASTERCARD")
		respWant(t, "ExpiryYear", card.ExpiryYear, "2050")
	})

	t.Run("parses the network token notification", func(t *testing.T) {
		n := respFixture(t, "notification-network-token.json")

		status, ok := n.Extra("networkTokenStatus")
		respWantOptional(t, "Extra(networkTokenStatus)", status, ok, "suspended")
		card, ok := n.CardData()
		respWant(t, "CardData present", ok, true)
		respWant(t, "BinLevel", card.BinLevel, "CLASSIC")
	})

	t.Run("a result value we have never seen reads as UNKNOWN rather than failing", func(t *testing.T) {
		n := respParseNotification(t, `{"result":"SOMETHING_NEW","transactionType":"NEWTYPE"}`)

		respWant(t, "Result", n.Result, bankart.ResultUnknown)
		respWant(t, "TransactionType", n.TransactionType, bankart.TypeUnknown)
	})

	t.Run("a field the gateway adds later is ignored, not fatal", func(t *testing.T) {
		n := respParseNotification(t, `{"result":"OK","somethingAddedIn2027":"value"}`)

		respWant(t, "IsSuccess", n.IsSuccess(), true)
	})

	t.Run("reports pending separately", func(t *testing.T) {
		n := respParseNotification(t, `{"result":"PENDING"}`)

		respWant(t, "IsPending", n.IsPending(), true)
		respWant(t, "IsSuccess", n.IsSuccess(), false)
	})

	t.Run("exposes reconciliation restatements", func(t *testing.T) {
		n := respParseNotification(t,
			`{"result":"OK","notificationSource":"reconciliation","amount":"8.50",`+
				`"originalAmount":"9.99","originalCurrency":"EUR"}`)

		source, ok := n.RestatedBy()
		respWantOptional(t, "RestatedBy", source, ok, "reconciliation")
		respWantDecimal(t, "OriginalAmount", n.OriginalAmount, "9.99")
		respWant(t, "OriginalCurrency", n.OriginalCurrency, "EUR")
		respWantDecimal(t, "Amount", n.Amount, "8.50")
	})

	t.Run("has no restatement when the gateway reports none", func(t *testing.T) {
		n := respParseNotification(t, `{"result":"OK"}`)

		_, ok := n.RestatedBy()
		respWant(t, "RestatedBy present", ok, false)
		_, ok = n.Extra("anything")
		respWant(t, "Extra present", ok, false)
	})

	t.Run("rejects a malformed body", func(t *testing.T) {
		_, err := bankart.ParseNotification([]byte("this is not json"))

		refused := respRefused(t, err, "Could not parse")
		respWant(t, "Cause != nil", refused.Cause != nil, true)
	})

	t.Run("rejects an empty body", func(t *testing.T) {
		for name, body := range map[string][]byte{"empty": {}, "nil": nil} {
			_, err := bankart.ParseNotification(body)

			refused := respRefused(t, err, "empty")
			respWant(t, name+" Cause == nil", refused.Cause == nil, true)
		}
	})

	t.Run("a body that is valid JSON but not an object is refused, not half-read", func(t *testing.T) {
		for _, body := range []string{"[]", `"OK"`} {
			_, err := bankart.ParseNotification([]byte(body))

			respRefused(t, err, "Could not parse")
		}
	})

	t.Run("a field of the wrong shape is refused rather than read as null", func(t *testing.T) {
		_, err := bankart.ParseNotification([]byte(`{"result":"OK","customer":"not-an-object"}`))

		refused := respRefused(t, err, "Could not parse")
		respWant(t, "Cause != nil", refused.Cause != nil, true)
	})
}
