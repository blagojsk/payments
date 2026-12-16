package bankart

import (
	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
)

// This file is the reading half of the mapping between this package's types and Bankart's wire shapes.
//
// Reading takes every field by name and ignores everything else: the docs reserve the right to add fields to
// responses and callbacks at any time, and a client that refused an unknown one would break on a gateway
// upgrade it had no say in. Each reader wraps a [jsonx.Reader], which records the first field of an unreadable
// shape, and answers it as the error; the value returned alongside an error is partial and must not be used.

func readTransactionResponse(o *jsonx.Object) (TransactionResponse, error) {
	r := jsonx.NewReader(o)
	response := TransactionResponse{
		Success:           r.Flag("success"),
		UUID:              r.String("uuid"),
		PurchaseID:        r.String("purchaseId"),
		ReturnType:        enumOf(r, "returnType", ParseReturnType),
		RedirectType:      enumOf(r, "redirectType", ParseRedirectType),
		RedirectURL:       r.String("redirectUrl"),
		RedirectQRCode:    r.String("redirectQRCode"),
		HTMLContent:       r.String("htmlContent"),
		PaymentDescriptor: r.String("paymentDescriptor"),
		PaymentMethod:     r.String("paymentMethod"),
		ReturnData:        readReturnData(r, "returnData"),
		ScheduleData:      jsonx.Nested(r, "scheduleData", readScheduleData),
		ExtraData:         r.Raw("extraData"),
		Errors:            jsonx.Items(r, "errors", readTransactionError),
	}
	return response, r.Err()
}

func readTransactionError(r *jsonx.Reader) TransactionError {
	return TransactionError{
		ErrorMessage:   r.String("errorMessage"),
		ErrorCode:      r.IntOr("errorCode", 0),
		AdapterMessage: r.String("adapterMessage"),
		AdapterCode:    r.String("adapterCode"),
	}
}

func readStatusResponse(o *jsonx.Object) (StatusResponse, error) {
	r := jsonx.NewReader(o)
	response := StatusResponse{
		Success:               r.Flag("success"),
		TransactionStatus:     r.String("transactionStatus"),
		UUID:                  r.String("uuid"),
		ReferenceUUID:         r.String("referenceUuid"),
		MerchantTransactionID: r.String("merchantTransactionId"),
		PurchaseID:            r.String("purchaseId"),
		TransactionType:       enumOf(r, "transactionType", ParseTransactionType),
		PaymentMethod:         r.String("paymentMethod"),
		Amount:                r.Decimal("amount"),
		Currency:              r.String("currency"),
		Customer:              jsonx.Nested(r, "customer", readCustomer),
		ReturnData:            readReturnData(r, "returnData"),
		// The specification never explains this map's keys, so they are passed through untouched.
		Schedules:        jsonx.ObjectMap(r, "schedules", readScheduleData),
		PayByLinkData:    jsonx.Nested(r, "payByLinkData", readPayByLinkData),
		ExtraData:        r.Raw("extraData"),
		MerchantMetaData: r.String("merchantMetaData"),
		Errors:           jsonx.Items(r, "errors", readStatusError),
	}
	return response, r.Err()
}

func readStatusError(r *jsonx.Reader) StatusError {
	return StatusError{
		Message:        r.String("message"),
		Code:           r.String("code"),
		AdapterMessage: r.String("adapterMessage"),
		AdapterCode:    r.String("adapterCode"),
	}
}

func readPayByLinkData(r *jsonx.Reader) PayByLinkData {
	return PayByLinkData{ExpiresAt: r.String("expiresAt"), CancelURL: r.String("cancelUrl")}
}

func readScheduleResponse(o *jsonx.Object) (ScheduleResponse, error) {
	r := jsonx.NewReader(o)
	response := ScheduleResponse{
		Success:    r.Flag("success"),
		ScheduleID: r.String("scheduleId"),
		// The schema declares registrationId and the examples send registrationUuid: both are read.
		RegistrationID:   r.String("registrationId"),
		RegistrationUUID: r.String("registrationUuid"),
		OldStatus:        enumOf(r, "oldStatus", ParseScheduleStatus),
		NewStatus:        enumOf(r, "newStatus", ParseScheduleStatus),
		ScheduledAt:      r.String("scheduledAt"),
		MerchantMetaData: r.String("merchantMetaData"),
		ErrorMessage:     r.String("errorMessage"),
		ErrorCode:        r.Int("errorCode"),
	}
	return response, r.Err()
}

func readScheduleData(r *jsonx.Reader) ScheduleData {
	return ScheduleData{
		ScheduleID:       r.String("scheduleId"),
		ScheduleStatus:   enumOf(r, "scheduleStatus", ParseScheduleStatus),
		ScheduledAt:      r.String("scheduledAt"),
		MerchantMetaData: r.String("merchantMetaData"),
	}
}

func readOptionsResponse(o *jsonx.Object) (OptionsResponse, error) {
	r := jsonx.NewReader(o)
	response := OptionsResponse{
		Success:      r.Flag("success"),
		Options:      readOptions(r.Value("options")),
		Error:        r.String("error"),
		ErrorMessage: r.String("errorMessage"),
	}
	return response, r.Err()
}

// readOptions reads the options list. It is declared an array of {key, value}, and the endpoint's own 200 example
// returns a map of key to value. Both are read, in document order, and leniently: an option is a label for a UI,
// so an odd entry becomes an empty option rather than a failed lookup, and anything that is neither an array nor
// an object is no options.
func readOptions(value any) []Option {
	var out []Option
	switch v := value.(type) {
	case []any:
		out = make([]Option, 0, len(v))
		for _, entry := range v {
			option, _ := entry.(*jsonx.Object)
			key, _ := option.Get("key")
			text, _ := option.Get("value")
			out = append(out, Option{Key: optionText(key), Value: optionText(text)})
		}
	case *jsonx.Object:
		out = make([]Option, 0, v.Len())
		for _, key := range v.Keys() {
			text, _ := v.Get(key)
			out = append(out, Option{Key: key, Value: optionText(text)})
		}
	}
	return out
}

// optionText is an option's key or value as text: text as it is, a number in plain form, a boolean as true or
// false, and "" for null and for an object or array.
func optionText(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case payments.Decimal:
		return v.String()
	case bool:
		if v {
			return "true"
		}
		return "false"
	}
	return ""
}

// readNotification reads a callback. Its error fields are read under both documented names: the prose table and
// every published example call them message and code, the OpenAPI Callback schema errorMessage and errorCode.
// The Bankart sim connector sent the prose names, with code a JSON number (observed 2026-10-28); the schema's are
// still read in case another deployment follows it. Where both arrive, the OpenAPI name wins, because the
// specification is the first source for this API.
func readNotification(o *jsonx.Object) (Notification, error) {
	r := jsonx.NewReader(o)
	errorMessage, hasErrorMessage := r.OptString("errorMessage")
	errorCode := r.Int("errorCode")
	n := Notification{
		Result:                enumOf(r, "result", ParseNotificationResult),
		UUID:                  r.String("uuid"),
		MerchantTransactionID: r.String("merchantTransactionId"),
		PurchaseID:            r.String("purchaseId"),
		TransactionType:       enumOf(r, "transactionType", ParseTransactionType),
		PaymentMethod:         r.String("paymentMethod"),
		Amount:                r.Decimal("amount"),
		Currency:              r.String("currency"),
	}
	if hasErrorMessage {
		n.Message = errorMessage
	} else {
		n.Message = r.String("message")
	}
	if errorCode != nil {
		n.Code = errorCode
	} else {
		n.Code = r.Int("code")
	}
	n.AdapterMessage = r.String("adapterMessage")
	n.AdapterCode = r.String("adapterCode")
	n.NotificationSource = r.String("notificationSource")
	n.OriginalAmount = r.Decimal("originalAmount")
	n.OriginalCurrency = r.String("originalCurrency")
	n.MerchantMetaData = r.String("merchantMetaData")
	n.Customer = jsonx.Nested(r, "customer", readCustomer)
	n.ReturnData = readReturnData(r, "returnData")
	n.ScheduleData = jsonx.Nested(r, "scheduleData", readScheduleData)
	n.ChargebackData = jsonx.Nested(r, "chargebackData", readChargebackData)
	n.ChargebackReversalData = jsonx.Nested(r, "chargebackReversalData", readChargebackReversalData)
	n.ExtraData = r.Raw("extraData")
	return n, r.Err()
}

func readChargebackData(r *jsonx.Reader) ChargebackData {
	return ChargebackData{
		OriginalUUID:                  r.String("originalUuid"),
		OriginalMerchantTransactionID: r.String("originalMerchantTransactionId"),
		Amount:                        r.Decimal("amount"),
		Currency:                      r.String("currency"),
		Reason:                        r.String("reason"),
		ChargebackDateTime:            r.String("chargebackDateTime"),
	}
}

func readChargebackReversalData(r *jsonx.Reader) ChargebackReversalData {
	return ChargebackReversalData{
		OriginalUUID:                  r.String("originalUuid"),
		OriginalMerchantTransactionID: r.String("originalMerchantTransactionId"),
		ChargebackUUID:                r.String("chargebackUuid"),
		Amount:                        r.Decimal("amount"),
		Currency:                      r.String("currency"),
		Reason:                        r.String("reason"),
		ReversalDateTime:              r.String("reversalDateTime"),
	}
}

func readCustomer(r *jsonx.Reader) Customer {
	return Customer{
		Identification:    r.String("identification"),
		FirstName:         r.String("firstName"),
		LastName:          r.String("lastName"),
		BirthDate:         r.String("birthDate"),
		Gender:            r.String("gender"),
		BillingAddress1:   r.String("billingAddress1"),
		BillingAddress2:   r.String("billingAddress2"),
		BillingCity:       r.String("billingCity"),
		BillingPostcode:   r.String("billingPostcode"),
		BillingState:      r.String("billingState"),
		BillingCountry:    r.String("billingCountry"),
		BillingPhone:      r.String("billingPhone"),
		ShippingFirstName: r.String("shippingFirstName"),
		ShippingLastName:  r.String("shippingLastName"),
		ShippingCompany:   r.String("shippingCompany"),
		ShippingAddress1:  r.String("shippingAddress1"),
		ShippingAddress2:  r.String("shippingAddress2"),
		ShippingCity:      r.String("shippingCity"),
		ShippingPostcode:  r.String("shippingPostcode"),
		ShippingState:     r.String("shippingState"),
		ShippingCountry:   r.String("shippingCountry"),
		ShippingPhone:     r.String("shippingPhone"),
		Company:           r.String("company"),
		Email:             r.String("email"),
		// The docs' example sends "false" as a string.
		EmailVerified: r.Bool("emailVerified"),
		IPAddress:     r.String("ipAddress"),
		NationalID:    r.String("nationalId"),
		ExtraData:     r.StringMap("extraData"),
		PaymentData:   jsonx.Nested(r, "paymentData", readPaymentData),
	}
}

func readPaymentData(r *jsonx.Reader) PaymentData {
	return PaymentData{IBANData: jsonx.Nested(r, "ibanData", readIbanData)}
}

func readIbanData(r *jsonx.Reader) IbanData {
	return IbanData{
		IBAN:        r.String("iban"),
		BIC:         r.String("bic"),
		MandateID:   r.String("mandateId"),
		MandateDate: r.String("mandateDate"),
	}
}

// cardWrapperKeys are the keys a card can be nested under, in the order they are tried.
var cardWrapperKeys = []string{"cardData", "creditcardData"}

// readReturnData reads key as returnData: a oneOf discriminated on _TYPE, flat in callbacks. The status API's own
// example instead nests the card under creditcardData with no discriminator, so a nested card is read first and
// given the key it arrived under as its type. A body with no usable discriminator but card-shaped fields is read
// as a card; anything else is nil rather than a guess.
func readReturnData(r *jsonx.Reader, key string) ReturnData {
	// Leniently: a returnData that is not an object is read as absent, not as an unreadable response, because the
	// transaction it rides on is still readable without it.
	if _, ok := r.Value(key).(*jsonx.Object); !ok {
		return nil
	}
	data := jsonx.Nested(r, key, func(c *jsonx.Reader) ReturnData {
		for _, wrapper := range cardWrapperKeys {
			if _, ok := c.Value(wrapper).(*jsonx.Object); !ok {
				continue
			}
			card := jsonx.Nested(c, wrapper, func(w *jsonx.Reader) ReturnData {
				kind := wrapper
				if w.Object().Has("_TYPE") {
					kind = w.String("_TYPE")
				}
				return readCard(w, kind)
			})
			return *card
		}
		if kind, ok := c.Value("_TYPE").(string); ok {
			switch kind {
			case "cardData":
				return readCard(c, kind)
			case "phoneData":
				return ReturnPhoneData{
					Kind:        kind,
					PhoneNumber: c.String("phoneNumber"),
					Country:     c.String("country"),
					Operator:    c.String("operator"),
				}
			case "ibanData":
				return ReturnIbanData{
					Kind:           kind,
					AccountOwner:   c.String("accountOwner"),
					IBAN:           c.String("iban"),
					BIC:            c.String("bic"),
					MandateID:      c.String("mandateId"),
					MandateDate:    c.String("mandateDate"),
					BankName:       c.String("bankName"),
					BankBranchName: c.String("bankBranchName"),
					Country:        c.String("country"),
				}
			case "walletData":
				return ReturnWalletData{
					Kind:              kind,
					WalletReferenceID: c.String("walletReferenceId"),
					WalletOwner:       c.String("walletOwner"),
					WalletType:        c.String("walletType"),
				}
			}
			return nil
		}
		if c.Object().Has("lastFourDigits") || c.Object().Has("cardHolder") {
			return readCard(c, c.String("_TYPE"))
		}
		return nil
	})
	return *data
}

func readCard(r *jsonx.Reader, kind string) CardData {
	return CardData{
		Kind: kind,
		// "type" on the wire is the card brand; the variant's own type is "_TYPE".
		Brand:          r.String("type"),
		CardHolder:     r.String("cardHolder"),
		ExpiryMonth:    r.String("expiryMonth"),
		ExpiryYear:     r.String("expiryYear"),
		BinDigits:      r.String("binDigits"),
		FirstSixDigits: r.String("firstSixDigits"),
		LastFourDigits: r.String("lastFourDigits"),
		Fingerprint:    r.String("fingerprint"),
		ThreeDSecure:   r.String("threeDSecure"),
		BinBrand:       r.String("binBrand"),
		BinBank:        r.String("binBank"),
		BinType:        r.String("binType"),
		BinLevel:       r.String("binLevel"),
		BinCountry:     r.String("binCountry"),
	}
}

// enumOf reads the enum field key through parse, "" where absent or null (Java's null).
func enumOf[E ~string](r *jsonx.Reader, key string, parse func(string) E) E {
	value, _ := jsonx.Enum(r, key, parse)
	return value
}
