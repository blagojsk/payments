package bankart

import "testing"

// All four _TYPE variants, so a non-card instrument stops reading as nothing.

func respWrapTransaction(returnData string) string {
	return `{"success":true,"returnType":"FINISHED","returnData":` + returnData + `}`
}

func respWrapStatus(returnData string) string {
	return `{"success":true,"transactionStatus":"FINISHED","returnData":` + returnData + `}`
}

func TestReturnData(t *testing.T) {
	t.Run("card data keeps its shape", func(t *testing.T) {
		data := respReturnData(t, `
			{"_TYPE":"cardData","type":"visa","cardHolder":"Ana Petrova","expiryMonth":"12",
			 "expiryYear":"2022","binDigits":"41111111","firstSixDigits":"411111",
			 "lastFourDigits":"1111","fingerprint":"9s92","threeDSecure":"OFF","binBrand":"VISA",
			 "binBank":"CHASE","binType":"credit","binLevel":"CLASSIC","binCountry":"US"}`)

		card, ok := data.(CardData)
		if !ok {
			t.Fatalf("returnData is %T, want CardData", data)
		}
		respEqual(t, "Type()", card.Type(), "cardData")
		respEqual(t, "Brand", card.Brand, "visa")
		respEqual(t, "LastFourDigits", card.LastFourDigits, "1111")
		respEqual(t, "BinCountry", card.BinCountry, "US")
		respEqual(t, "BinType", card.BinType, "credit")
		respEqual(t, "BinLevel", card.BinLevel, "CLASSIC")
		respEqual(t, "BinBank", card.BinBank, "CHASE")
		respEqual(t, "CardHolder", card.CardHolder, "Ana Petrova")
		respEqual(t, "ExpiryMonth", card.ExpiryMonth, "12")
		respEqual(t, "ExpiryYear", card.ExpiryYear, "2022")
		respEqual(t, "BinDigits", card.BinDigits, "41111111")
		respEqual(t, "FirstSixDigits", card.FirstSixDigits, "411111")
		respEqual(t, "Fingerprint", card.Fingerprint, "9s92")
		respEqual(t, "ThreeDSecure", card.ThreeDSecure, "OFF")
		respEqual(t, "BinBrand", card.BinBrand, "VISA")
	})

	t.Run("iban data parses rather than reading as nil", func(t *testing.T) {
		data := respReturnData(t, `
			{"_TYPE":"ibanData","accountOwner":"Ana Petrova","iban":"AT483200000012345864",
			 "bic":"EXMPATW1","mandateId":"1234","mandateDate":"2026-03-01",
			 "bankName":"Example Bank","bankBranchName":"Graz","country":"AT"}`)

		iban, ok := data.(ReturnIbanData)
		if !ok {
			t.Fatalf("returnData is %T, want ReturnIbanData", data)
		}
		respEqual(t, "Type()", iban.Type(), "ibanData")
		respEqual(t, "AccountOwner", iban.AccountOwner, "Ana Petrova")
		respEqual(t, "IBAN", iban.IBAN, "AT483200000012345864")
		respEqual(t, "BIC", iban.BIC, "EXMPATW1")
		respEqual(t, "MandateID", iban.MandateID, "1234")
		respEqual(t, "MandateDate", iban.MandateDate, "2026-03-01")
		respEqual(t, "BankName", iban.BankName, "Example Bank")
		respEqual(t, "BankBranchName", iban.BankBranchName, "Graz")
		respEqual(t, "Country", iban.Country, "AT")
	})

	t.Run("phone data", func(t *testing.T) {
		data := respReturnData(t, `{"_TYPE":"phoneData","phoneNumber":"+38970123456","country":"MK","operator":"A1"}`)

		phone, ok := data.(ReturnPhoneData)
		if !ok {
			t.Fatalf("returnData is %T, want ReturnPhoneData", data)
		}
		respEqual(t, "Type()", phone.Type(), "phoneData")
		respEqual(t, "PhoneNumber", phone.PhoneNumber, "+38970123456")
		respEqual(t, "Country", phone.Country, "MK")
		respEqual(t, "Operator", phone.Operator, "A1")
	})

	t.Run("wallet data", func(t *testing.T) {
		data := respReturnData(t, `
			{"_TYPE":"walletData","walletReferenceId":"WAL-0001","walletOwner":"Ana Petrova","walletType":"PayPal"}`)

		wallet, ok := data.(ReturnWalletData)
		if !ok {
			t.Fatalf("returnData is %T, want ReturnWalletData", data)
		}
		respEqual(t, "Type()", wallet.Type(), "walletData")
		respEqual(t, "WalletReferenceID", wallet.WalletReferenceID, "WAL-0001")
		respEqual(t, "WalletOwner", wallet.WalletOwner, "Ana Petrova")
		respEqual(t, "WalletType", wallet.WalletType, "PayPal")
	})

	t.Run("the status API's nested card shape still reads as a card", func(t *testing.T) {
		nested, ok := respReturnData(t, `{"creditcardData":{"lastFourDigits":"4321"}}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "LastFourDigits", nested.LastFourDigits, "4321")
		respEqual(t, "Type()", nested.Type(), "creditcardData")

		typed, ok := respReturnData(t, `{"cardData":{"lastFourDigits":"9999","_TYPE":"cardData"}}`).(CardData)
		respEqual(t, "is a card", ok, true)
		respEqual(t, "Type()", typed.Type(), "cardData")
	})

	t.Run("a flat card payload with no _TYPE is still a card", func(t *testing.T) {
		_, ok := respReturnData(t, `{"lastFourDigits":"1111"}`).(CardData)
		respEqual(t, "lastFourDigits is a card", ok, true)
		_, ok = respReturnData(t, `{"cardHolder":"Ana Petrova"}`).(CardData)
		respEqual(t, "cardHolder is a card", ok, true)
	})

	t.Run("card data accessors are reachable through every carrier", func(t *testing.T) {
		card := `{"_TYPE":"cardData","lastFourDigits":"1111"}`
		iban := `{"_TYPE":"ibanData","iban":"AT12"}`

		got, ok := respTransaction(t, respWrapTransaction(card)).CardData()
		respEqual(t, "transaction card present", ok, true)
		respEqual(t, "transaction LastFourDigits", got.LastFourDigits, "1111")
		_, ok = respTransaction(t, respWrapTransaction(iban)).CardData()
		respEqual(t, "transaction iban is no card", ok, false)
		got, ok = respStatus(t, respWrapStatus(card)).CardData()
		respEqual(t, "status card present", ok, true)
		respEqual(t, "status LastFourDigits", got.LastFourDigits, "1111")
		_, ok = respStatus(t, respWrapStatus(iban)).CardData()
		respEqual(t, "status iban is no card", ok, false)
	})
}
