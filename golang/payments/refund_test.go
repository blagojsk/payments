package payments_test

import (
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
)

func TestRefundRequest(t *testing.T) {
	coreRun(t, "refuses an absent payment ref", func(t *testing.T) {
		coreRefuses(t, payments.RefundRequest{}.Validate(), "paymentRef")
		_, err := payments.FullRefund("")
		coreRefuses(t, err, "paymentRef")
	})
	coreRun(t, "refuses a blank payment ref", func(t *testing.T) {
		coreRefuses(t, payments.RefundRequest{PaymentRef: "   "}.Validate(), "paymentRef")
		_, err := payments.PartialRefund("   ", coreTenEuro())
		coreRefuses(t, err, "paymentRef")
	})
	coreRun(t, "FullRefund refunds everything and carries no amount", func(t *testing.T) {
		request := coreMust(payments.FullRefund("payment-1"))
		coreEqual(t, "IsFull", request.IsFull(), true)
		_, present := request.PartialAmount()
		coreEqual(t, "PartialAmount present", present, false)
		coreEqual(t, "PaymentRef", request.PaymentRef, "payment-1")
	})
	// Java's "partial refuses a null amount": a Money is a value, so the nearest refusal is an amount with no
	// currency, which is what an uninitialised Money is.
	coreRun(t, "PartialRefund refuses an amount that was never filled in", func(t *testing.T) {
		_, err := payments.PartialRefund("payment-1", payments.Money{})
		coreRefuses(t, err, "currency")
	})
	coreRun(t, "PartialRefund carries the stated amount", func(t *testing.T) {
		amount := coreTenEuro()
		request := coreMust(payments.PartialRefund("payment-1", amount))
		coreEqual(t, "IsFull", request.IsFull(), false)
		got, present := request.PartialAmount()
		coreEqual(t, "PartialAmount present", present, true)
		coreEqual(t, "PartialAmount", got.Equal(amount), true)
	})
	coreRun(t, "PartialRefund does not alias the caller's amount", func(t *testing.T) {
		amount := coreTenEuro()
		request := coreMust(payments.PartialRefund("payment-1", amount))
		amount.Currency = "USD"
		got, _ := request.PartialAmount()
		coreEqual(t, "Currency", got.Currency, "EUR")
	})
	coreRun(t, "WithMerchantReference leaves the original untouched", func(t *testing.T) {
		original := coreMust(payments.FullRefund("payment-1"))
		withReference := original.WithMerchantReference("refund-1")

		coreEqual(t, "original MerchantReference", original.MerchantReference, "")
		coreEqual(t, "copy MerchantReference", withReference.MerchantReference, "refund-1")
		coreEqual(t, "copy PaymentRef", withReference.PaymentRef, "payment-1")
	})
	coreRun(t, "WithReason leaves the original untouched", func(t *testing.T) {
		original := coreMust(payments.FullRefund("payment-1"))
		withReason := original.WithReason("customer request")

		coreEqual(t, "original Reason", original.Reason, "")
		coreEqual(t, "copy Reason", withReason.Reason, "customer request")
		coreEqual(t, "copy PaymentRef", withReason.PaymentRef, "payment-1")
	})
}

func TestRefundReceipt(t *testing.T) {
	acceptedAt := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

	coreRun(t, "refuses an absent refund ref", func(t *testing.T) {
		_, err := payments.NewRefundReceipt("", "payment-1", payments.Money{}, false, acceptedAt)
		coreRefuses(t, err, "refundRef")
	})
	coreRun(t, "refuses a blank refund ref", func(t *testing.T) {
		_, err := payments.NewRefundReceipt("   ", "payment-1", payments.Money{}, false, acceptedAt)
		coreRefuses(t, err, "refundRef")
	})
	coreRun(t, "refuses an absent acceptedAt", func(t *testing.T) {
		_, err := payments.NewRefundReceipt("refund-1", "payment-1", payments.Money{}, false, time.Time{})
		coreRefuses(t, err, "acceptedAt")
	})
	coreRun(t, "Validate applies the same refusals to a literal", func(t *testing.T) {
		coreRefuses(t, payments.RefundReceipt{AcceptedAt: acceptedAt}.Validate(), "refundRef")
		coreRefuses(t, payments.RefundReceipt{RefundRef: "refund-1"}.Validate(), "acceptedAt")
	})
	coreRun(t, "carries every field it was given", func(t *testing.T) {
		amount := coreTenEuro()
		receipt := coreMust(payments.NewRefundReceipt("refund-1", "payment-1", amount, true, acceptedAt))

		coreEqual(t, "RefundRef", receipt.RefundRef, "refund-1")
		coreEqual(t, "PaymentRef", receipt.PaymentRef, "payment-1")
		coreEqual(t, "Amount", receipt.Amount.Equal(amount), true)
		coreEqual(t, "Pending", receipt.Pending, true)
		coreSameTime(t, "AcceptedAt", receipt.AcceptedAt, acceptedAt)
	})
	coreRun(t, "an amount the provider did not state is accepted", func(t *testing.T) {
		receipt := coreMust(payments.NewRefundReceipt("refund-1", "payment-1", payments.Money{}, false, acceptedAt))
		coreEqual(t, "Amount", receipt.Amount, payments.Money{})
	})
}
