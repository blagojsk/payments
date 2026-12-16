package bankart

import (
	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
)

// NotificationAcknowledgement is the body every notification must be answered with, verbatim. Paired with HTTP
// 200 it stops the retry schedule; anything else and the gateway keeps re-sending.
const NotificationAcknowledgement = "OK"

// Notification is an asynchronous status notification: the gateway's authoritative word on a transaction.
//
// For anything involving a redirect this is the only trustworthy outcome; the customer's return to your success
// URL is not one, and the docs say so outright.
//
// Two properties of the delivery shape how it must be handled, both documented: it is retried until
// acknowledged, so the same notification arrives more than once; and a transaction may go from failed to
// successful, so a later notification about a transaction you already settled is legitimate rather than a
// replay. Both point the same way: process by UUID idempotently, and let the newest state win.
type Notification struct {
	Result                NotificationResult
	UUID                  string
	MerchantTransactionID string
	PurchaseID            string
	TransactionType       TransactionType
	PaymentMethod         string
	Amount                *payments.Decimal
	Currency              string
	// Message is the error message on a failed transaction, read from errorMessage or message; errorMessage wins
	// when both arrive, as recorded where callbacks are read.
	Message string
	// Code is the error code on a failed transaction, read from errorCode or code. The docs' field table types it
	// as a number while their own example sends "2016" as a string; both parse. Nil when neither arrived.
	Code           *int
	AdapterMessage string
	AdapterCode    string
	// NotificationSource is set to reconciliation or settlement when an amount or currency changed after the
	// fact, in which case OriginalAmount carries what it used to be.
	NotificationSource string
	OriginalAmount     *payments.Decimal
	OriginalCurrency   string
	MerchantMetaData   string
	Customer           *Customer
	ReturnData         ReturnData
	// ScheduleData is the schedule this charge belongs to, present only when it belongs to one. It is the sole
	// marker of a recurring charge: transactionType has no SCHEDULE value, so a schedule's own debit is delivered
	// as a plain DEBIT and nothing else distinguishes it.
	ScheduleData           *ScheduleData
	ChargebackData         *ChargebackData
	ChargebackReversalData *ChargebackReversalData
	ExtraData              *jsonx.Object
}

// IsSuccess reports whether the transaction succeeded.
func (n Notification) IsSuccess() bool { return n.Result == ResultOK }

// IsError reports whether the transaction failed.
func (n Notification) IsError() bool { return n.Result == ResultError }

// IsPending is true while the transaction is still in flight. A further notification will follow when it settles.
func (n Notification) IsPending() bool { return n.Result == ResultPending }

// IsChargeback reports whether this notification announces a chargeback.
func (n Notification) IsChargeback() bool { return n.TransactionType == TypeChargeback }

// IsScheduled is true when this charge belongs to a schedule, which is the only signal that it is recurring.
func (n Notification) IsScheduled() bool { return n.ScheduleData != nil }

// CardData is the instrument as a card, when that is what it was. It is false for iban, phone, wallet or nothing.
func (n Notification) CardData() (CardData, bool) { return cardOf(n.ReturnData) }

// RestatedBy is the notificationSource, present when the amount or currency was restated during reconciliation
// or settlement.
func (n Notification) RestatedBy() (string, bool) {
	return n.NotificationSource, n.NotificationSource != ""
}

// Extra is the extraData entry under key as text (see [TransactionResponse.RemainingAmount] for the rendering),
// and whether it was there.
func (n Notification) Extra(key string) (string, bool) { return extraText(n.ExtraData, key) }

// ChargebackData holds the details of a chargeback, present on a notification whose transactionType is CHARGEBACK.
//
// OriginalUUID points at the transaction being reversed. That, not the notification's own UUID, is what
// identifies the order that lost its money.
type ChargebackData struct {
	OriginalUUID                  string
	OriginalMerchantTransactionID string
	Amount                        *payments.Decimal
	Currency                      string
	Reason                        string
	ChargebackDateTime            string
}

// ChargebackReversalData holds the details of a chargeback that was itself reversed, e.g. after a won dispute.
type ChargebackReversalData struct {
	OriginalUUID                  string
	OriginalMerchantTransactionID string
	ChargebackUUID                string
	Amount                        *payments.Decimal
	Currency                      string
	Reason                        string
	ReversalDateTime              string
}

// ParseNotification turns a callback body into a [Notification].
//
// The payload is JSON. The integration guide calls it "a notification XML", but that wording survives from the
// gateway's older XML API: the API Reference V3, which the guide itself points at for the details, publishes JSON
// for every notification variant, and the same page distinguishes referenceTransactionId (XML) from
// referenceUuid (JSON).
//
// An empty body, malformed JSON, a top level that is not an object and a field of the wrong shape all come back
// as a [*NotificationError], the last three wrapping their cause.
//
// Answering the request is half the contract and it is not this function's job to do it for you: respond HTTP
// 200 with the body [NotificationAcknowledgement], and do it only once the notification is durably recorded.
// Acknowledging first and persisting after converts a crash into a silently lost payment, because the gateway
// will not send it again.
func ParseNotification(body []byte) (Notification, error) {
	if len(body) == 0 {
		// Called out separately so the message names what happened, rather than sending the reader looking for a
		// malformed payload that is not there.
		return Notification{}, &NotificationError{Message: "Notification body was empty"}
	}
	object, err := jsonx.ParseObject(string(body))
	if err == nil {
		var notification Notification
		if notification, err = readNotification(object); err == nil {
			return notification, nil
		}
	}
	return Notification{}, &NotificationError{Message: "Could not parse notification body", Cause: err}
}
