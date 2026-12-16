package payments_test

import (
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func TestRedirectTarget(t *testing.T) {
	coreRun(t, "refuses an absent redirect URL", func(t *testing.T) {
		_, err := payments.NewRedirectTarget("", false, "", "checkout-1")
		coreRefuses(t, err, "redirectUrl")
	})
	coreRun(t, "refuses a blank redirect URL", func(t *testing.T) {
		_, err := payments.NewRedirectTarget("   ", false, "", "checkout-1")
		coreRefuses(t, err, "redirectUrl")
	})
	coreRun(t, "Validate applies the same refusal to a literal", func(t *testing.T) {
		coreRefuses(t, payments.RedirectTarget{CheckoutRef: "checkout-1"}.Validate(), "redirectUrl")
	})
	coreRun(t, "RedirectTargetOf builds a plain browser redirect with no machine-payment rail", func(t *testing.T) {
		target := coreMust(payments.RedirectTargetOf("https://pay.example/checkout", "checkout-1"))
		coreEqual(t, "RedirectURL", target.RedirectURL, "https://pay.example/checkout")
		coreEqual(t, "Iframe", target.Iframe, false)
		coreEqual(t, "CheckoutRef", target.CheckoutRef, "checkout-1")
		_, present := target.MachinePayment()
		coreEqual(t, "MachinePayment present", present, false)
	})
	coreRun(t, "the machine payment URL is present when the provider offers one", func(t *testing.T) {
		target := coreMust(payments.NewRedirectTarget(
			"https://pay.example/checkout", true, "https://pay.example/x402", "checkout-1"))
		url, present := target.MachinePayment()
		coreEqual(t, "MachinePayment present", present, true)
		coreEqual(t, "MachinePayment", url, "https://pay.example/x402")
		coreEqual(t, "Iframe", target.Iframe, true)
	})
}
