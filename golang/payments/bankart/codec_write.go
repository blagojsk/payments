package bankart

import (
	"reflect"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
)

// This file is the one mapping from this package's request types to Bankart's wire shapes. Every wire name, and
// the order fields are written in, is that struct's field order, which is what the Java library sent when
// Jackson wrote its records. Where the wire name differs from the field, the exception is spelled out at the line
// that writes it.
//
// An absent value (empty text, nil pointer, nil map) is omitted rather than written as null: the gateway's
// schemas declare additionalProperties: false with no nullable fields.

// writeRequest is the compact JSON body for one request, exactly as it is signed and transmitted.
//
// The value types a request nests (Customer, ThreeDSecureData, Schedule, PayByLink, PaymentData, IbanData) are
// written the same way on their own, so each one's wire shape can be asserted directly. Each type is accepted by
// value or by pointer.
//
// It returns an error for a type that is not a request, which is a bug in the caller.
func writeRequest(request any) (string, error) {
	if v := reflect.ValueOf(request); v.Kind() == reflect.Pointer && !v.IsNil() {
		request = v.Elem().Interface()
	}
	var fields *jsonx.Fields
	switch r := request.(type) {
	case Customer:
		fields = customerFields(&r)
	case ThreeDSecureData:
		fields = threeDSecureFields(&r)
	case Schedule:
		fields = scheduleFields(&r)
	case PayByLink:
		fields = payByLinkFields(&r)
	case PaymentData:
		fields = paymentDataFields(&r)
	case IbanData:
		fields = ibanDataFields(&r)
	case PaymentRequest:
		fields = paymentFields(r)
	case CaptureRequest:
		fields = captureFields(r)
	case VoidRequest:
		fields = voidFields(r)
	case RefundRequest:
		fields = refundFields(r)
	case PayoutRequest:
		fields = payoutFields(r)
	case RegisterRequest:
		fields = registerFields(r)
	case DeregisterRequest:
		fields = deregisterFields(r)
	case IncrementalAuthorizationRequest:
		fields = incrementalAuthorizationFields(r)
	case StartScheduleRequest:
		fields = scheduleChangeFields(r.RegistrationUUID, r.Amount, r.Currency, r.PeriodLength, r.PeriodUnit,
			r.StartDateTime, r.MerchantMetaData, r.CallbackURL)
	case UpdateScheduleRequest:
		fields = scheduleChangeFields(r.RegistrationUUID, r.Amount, r.Currency, r.PeriodLength, r.PeriodUnit,
			r.StartDateTime, r.MerchantMetaData, r.CallbackURL)
	case ContinueScheduleRequest:
		fields = jsonx.NewFields().Put("continueDateTime", optText(r.ContinueDateTime))
	case OptionsRequest:
		fields = jsonx.NewFields().Put("parameters", optAnyMap(r.Parameters))
	default:
		return "", payments.InvalidArgument("request", "not a request: %T", request)
	}
	return jsonx.WriteChecked(fields)
}

// optText is the field value for a string: absent when empty.
func optText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// optFlag is the field value for an optional boolean.
func optFlag(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}

// optInt is the field value for an optional integer.
func optInt(n *int) any {
	if n == nil {
		return nil
	}
	return *n
}

// optWire is the field value for an enum: absent when it is the empty value or has no wire spelling.
func optWire(e interface{ Wire() string }) any { return optText(e.Wire()) }

// optStringMap is the field value for a string map: absent when nil, {} when empty.
func optStringMap(m map[string]string) any {
	if m == nil {
		return nil
	}
	return m
}

// optAnyMap is the field value for a free-form map: absent when nil, {} when empty.
func optAnyMap(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}

func paymentFields(r PaymentRequest) *jsonx.Fields {
	return jsonx.NewFields().
		Put("merchantTransactionId", optText(r.MerchantTransactionID)).
		Put("amount", jsonx.Amount(&r.Amount)).
		Put("currency", optText(r.Currency)).
		Put("surchargeAmount", jsonx.Amount(r.SurchargeAmount)).
		Put("captureInMinutes", optText(r.CaptureInMinutes)).
		Put("additionalId1", optText(r.AdditionalID1)).
		Put("additionalId2", optText(r.AdditionalID2)).
		Put("extraData", optStringMap(r.ExtraData)).
		Put("merchantMetaData", optText(r.MerchantMetaData)).
		Put("referenceUuid", optText(r.ReferenceUUID)).
		Put("successUrl", optText(r.SuccessURL)).
		Put("cancelUrl", optText(r.CancelURL)).
		Put("errorUrl", optText(r.ErrorURL)).
		Put("callbackUrl", optText(r.CallbackURL)).
		Put("transactionToken", optText(r.TransactionToken)).
		Put("description", optText(r.Description)).
		Put("withRegister", optFlag(r.WithRegister)).
		Put("transactionIndicator", optWire(r.TransactionIndicator)).
		Put("customer", customerFields(r.Customer)).
		Put("threeDSecureData", threeDSecureFields(r.ThreeDSecureData)).
		Put("schedule", scheduleFields(r.Schedule)).
		Put("payByLink", payByLinkFields(r.PayByLink)).
		Put("language", optText(r.Language)).
		Put("includeTracing", optFlag(r.IncludeTracing))
}

func captureFields(r CaptureRequest) *jsonx.Fields {
	return jsonx.NewFields().
		Put("merchantTransactionId", optText(r.MerchantTransactionID)).
		Put("referenceUuid", optText(r.ReferenceUUID)).
		Put("amount", jsonx.Amount(&r.Amount)).
		Put("currency", optText(r.Currency)).
		Put("additionalId1", optText(r.AdditionalID1)).
		Put("additionalId2", optText(r.AdditionalID2)).
		Put("extraData", optStringMap(r.ExtraData)).
		Put("merchantMetaData", optText(r.MerchantMetaData)).
		Put("description", optText(r.Description))
}

func voidFields(r VoidRequest) *jsonx.Fields {
	return jsonx.NewFields().
		Put("merchantTransactionId", optText(r.MerchantTransactionID)).
		Put("referenceUuid", optText(r.ReferenceUUID)).
		Put("amount", jsonx.Amount(r.Amount)).
		Put("currency", optText(r.Currency)).
		Put("additionalId1", optText(r.AdditionalID1)).
		Put("additionalId2", optText(r.AdditionalID2)).
		Put("extraData", optStringMap(r.ExtraData)).
		Put("merchantMetaData", optText(r.MerchantMetaData))
}

func refundFields(r RefundRequest) *jsonx.Fields {
	return jsonx.NewFields().
		Put("merchantTransactionId", optText(r.MerchantTransactionID)).
		Put("referenceUuid", optText(r.ReferenceUUID)).
		Put("amount", jsonx.Amount(&r.Amount)).
		Put("currency", optText(r.Currency)).
		Put("additionalId1", optText(r.AdditionalID1)).
		Put("additionalId2", optText(r.AdditionalID2)).
		Put("extraData", optStringMap(r.ExtraData)).
		Put("merchantMetaData", optText(r.MerchantMetaData)).
		Put("callbackUrl", optText(r.CallbackURL)).
		Put("transactionToken", optText(r.TransactionToken)).
		Put("description", optText(r.Description))
}

func payoutFields(r PayoutRequest) *jsonx.Fields {
	return jsonx.NewFields().
		Put("merchantTransactionId", optText(r.MerchantTransactionID)).
		Put("amount", jsonx.Amount(&r.Amount)).
		Put("currency", optText(r.Currency)).
		Put("referenceUuid", optText(r.ReferenceUUID)).
		Put("transactionToken", optText(r.TransactionToken)).
		Put("additionalId1", optText(r.AdditionalID1)).
		Put("additionalId2", optText(r.AdditionalID2)).
		Put("extraData", optStringMap(r.ExtraData)).
		Put("merchantMetaData", optText(r.MerchantMetaData)).
		Put("callbackUrl", optText(r.CallbackURL)).
		Put("description", optText(r.Description)).
		Put("customer", customerFields(r.Customer)).
		Put("payByLink", payByLinkFields(r.PayByLink))
}

func registerFields(r RegisterRequest) *jsonx.Fields {
	return jsonx.NewFields().
		Put("merchantTransactionId", optText(r.MerchantTransactionID)).
		Put("additionalId1", optText(r.AdditionalID1)).
		Put("additionalId2", optText(r.AdditionalID2)).
		Put("extraData", optStringMap(r.ExtraData)).
		Put("merchantMetaData", optText(r.MerchantMetaData)).
		Put("successUrl", optText(r.SuccessURL)).
		Put("cancelUrl", optText(r.CancelURL)).
		Put("errorUrl", optText(r.ErrorURL)).
		Put("callbackUrl", optText(r.CallbackURL)).
		Put("transactionToken", optText(r.TransactionToken)).
		Put("description", optText(r.Description)).
		Put("customer", customerFields(r.Customer)).
		Put("threeDSecureData", threeDSecureFields(r.ThreeDSecureData)).
		Put("schedule", scheduleFields(r.Schedule)).
		Put("payByLink", payByLinkFields(r.PayByLink)).
		Put("language", optText(r.Language))
}

func deregisterFields(r DeregisterRequest) *jsonx.Fields {
	return jsonx.NewFields().
		Put("merchantTransactionId", optText(r.MerchantTransactionID)).
		Put("referenceUuid", optText(r.ReferenceUUID)).
		Put("tokenType", optWire(r.TokenType)).
		Put("additionalId1", optText(r.AdditionalID1)).
		Put("additionalId2", optText(r.AdditionalID2)).
		Put("extraData", optStringMap(r.ExtraData)).
		Put("merchantMetaData", optText(r.MerchantMetaData))
}

func incrementalAuthorizationFields(r IncrementalAuthorizationRequest) *jsonx.Fields {
	return jsonx.NewFields().
		Put("merchantTransactionId", optText(r.MerchantTransactionID)).
		Put("referenceUuid", optText(r.ReferenceUUID)).
		Put("amount", jsonx.Amount(&r.Amount)).
		Put("currency", optText(r.Currency)).
		Put("additionalId1", optText(r.AdditionalID1)).
		Put("additionalId2", optText(r.AdditionalID2)).
		Put("referenceSchemeLifecycleIdentifier", optText(r.ReferenceSchemeLifecycleIdentifier)).
		Put("extraData", optStringMap(r.ExtraData)).
		Put("merchantMetaData", optText(r.MerchantMetaData)).
		Put("successUrl", optText(r.SuccessURL)).
		Put("cancelUrl", optText(r.CancelURL)).
		Put("errorUrl", optText(r.ErrorURL)).
		Put("callbackUrl", optText(r.CallbackURL)).
		Put("description", optText(r.Description)).
		Put("transactionIndicator", optWire(r.TransactionIndicator)).
		Put("language", optText(r.Language))
}

// scheduleChangeFields is the one shape StartScheduleRequest and UpdateScheduleRequest share.
func scheduleChangeFields(registrationUUID string, amount *payments.Decimal, currency string, periodLength *int,
	periodUnit SchedulePeriodUnit, startDateTime, merchantMetaData, callbackURL string) *jsonx.Fields {
	return jsonx.NewFields().
		Put("registrationUuid", optText(registrationUUID)).
		Put("amount", jsonx.Amount(amount)).
		Put("currency", optText(currency)).
		Put("periodLength", optInt(periodLength)).
		Put("periodUnit", optWire(periodUnit)).
		Put("startDateTime", optText(startDateTime)).
		Put("merchantMetaData", optText(merchantMetaData)).
		Put("callbackUrl", optText(callbackURL))
}

// The value types below answer a nil *jsonx.Fields for a nil input, which Put omits.

func scheduleFields(s *Schedule) *jsonx.Fields {
	if s == nil {
		return nil
	}
	return jsonx.NewFields().
		Put("amount", jsonx.Amount(&s.Amount)).
		Put("currency", optText(s.Currency)).
		Put("periodLength", optInt(s.PeriodLength)).
		Put("periodUnit", optWire(s.PeriodUnit)).
		Put("startDateTime", optText(s.StartDateTime)).
		Put("merchantMetaData", optText(s.MerchantMetaData)).
		Put("callbackUrl", optText(s.CallbackURL))
}

func payByLinkFields(p *PayByLink) *jsonx.Fields {
	if p == nil {
		return nil
	}
	return jsonx.NewFields().
		Put("sendByEmail", optFlag(p.SendByEmail)).
		Put("expirationInMinute", optInt(p.ExpirationInMinute))
}

func threeDSecureFields(t *ThreeDSecureData) *jsonx.Fields {
	if t == nil {
		return nil
	}
	return jsonx.NewFields().
		// "3dsecure" is the wire name; no Go identifier can carry it.
		Put("3dsecure", optWire(t.ThreeDSecure)).
		Put("schemeId", optText(t.SchemeID)).
		Put("channel", optText(t.Channel)).
		Put("authenticationIndicator", optText(t.AuthenticationIndicator)).
		Put("cardholderAuthenticationMethod", optText(t.CardholderAuthenticationMethod)).
		Put("cardholderAuthenticationDateTime", optText(t.CardholderAuthenticationDateTime))
}

func customerFields(c *Customer) *jsonx.Fields {
	if c == nil {
		return nil
	}
	return jsonx.NewFields().
		Put("identification", optText(c.Identification)).
		Put("firstName", optText(c.FirstName)).
		Put("lastName", optText(c.LastName)).
		Put("birthDate", optText(c.BirthDate)).
		Put("gender", optText(c.Gender)).
		Put("billingAddress1", optText(c.BillingAddress1)).
		Put("billingAddress2", optText(c.BillingAddress2)).
		Put("billingCity", optText(c.BillingCity)).
		Put("billingPostcode", optText(c.BillingPostcode)).
		Put("billingState", optText(c.BillingState)).
		Put("billingCountry", optText(c.BillingCountry)).
		Put("billingPhone", optText(c.BillingPhone)).
		Put("shippingFirstName", optText(c.ShippingFirstName)).
		Put("shippingLastName", optText(c.ShippingLastName)).
		Put("shippingCompany", optText(c.ShippingCompany)).
		Put("shippingAddress1", optText(c.ShippingAddress1)).
		Put("shippingAddress2", optText(c.ShippingAddress2)).
		Put("shippingCity", optText(c.ShippingCity)).
		Put("shippingPostcode", optText(c.ShippingPostcode)).
		Put("shippingState", optText(c.ShippingState)).
		Put("shippingCountry", optText(c.ShippingCountry)).
		Put("shippingPhone", optText(c.ShippingPhone)).
		Put("company", optText(c.Company)).
		Put("email", optText(c.Email)).
		Put("emailVerified", optFlag(c.EmailVerified)).
		Put("ipAddress", optText(c.IPAddress)).
		Put("nationalId", optText(c.NationalID)).
		Put("extraData", optStringMap(c.ExtraData)).
		Put("paymentData", paymentDataFields(c.PaymentData))
}

func paymentDataFields(p *PaymentData) *jsonx.Fields {
	if p == nil {
		return nil
	}
	return jsonx.NewFields().Put("ibanData", ibanDataFields(p.IBANData))
}

func ibanDataFields(i *IbanData) *jsonx.Fields {
	if i == nil {
		return nil
	}
	return jsonx.NewFields().
		Put("iban", optText(i.IBAN)).
		Put("bic", optText(i.BIC)).
		Put("mandateId", optText(i.MandateID)).
		Put("mandateDate", optText(i.MandateDate))
}
