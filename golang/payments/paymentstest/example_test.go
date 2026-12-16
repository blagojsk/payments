package paymentstest_test

import (
	"errors"
	"fmt"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/paymentstest"
)

// The examples in this file are the code blocks of README.md's "Testing against this SPI". All of them run
// offline and their output is checked.

// begin is the consumer's code under test: it starts a checkout and says what became of it.
func begin(provider payments.Provider, orderRef string) (string, error) {
	amount, err := payments.MoneyOf("9.99", "EUR")
	if err != nil {
		return "", err
	}
	intent, err := payments.NewIntentBuilder(orderRef).
		Amount(amount).
		URLs("https://shop.example/ok", "https://shop.example/cancel", "https://shop.example/error", "https://shop.example/callback").
		Build()
	if err != nil {
		return "", err
	}
	target, err := provider.StartCheckout(intent)
	if err != nil {
		var failed *payments.ProviderError
		if errors.As(err, &failed) && failed.OutcomeUnknown {
			return "", fmt.Errorf("do not retry %s, ask the provider first: %w", orderRef, err)
		}
		return "", err
	}
	return target.RedirectURL, nil
}

func ExampleRecording() {
	target, err := payments.RedirectTargetOf("https://pay.example/abc", "chk_abc")
	if err != nil {
		fmt.Println(err)
		return
	}

	// The virtual connector: it answers in order, and a scripted error is returned rather than a result.
	virtual := paymentstest.NewRecording().
		WillReturnCheckout(target).
		WillFailCheckout(&payments.ProviderError{Message: "timed out", Provider: paymentstest.DefaultID, OutcomeUnknown: true})

	redirectURL, err := begin(virtual, "order-1")
	fmt.Println(redirectURL, err)

	_, err = begin(virtual, "order-2")
	fmt.Println(err)

	// Nothing is left in the script, so a third call is an error naming what to script, never a quiet zero value.
	_, err = begin(virtual, "order-3")
	fmt.Println(errors.Is(err, payments.ErrNothingScripted))

	// The call log: every intent the code under test sent.
	last, _ := virtual.LastCheckout()
	fmt.Println(len(virtual.Checkouts()), last.MerchantReference, virtual.ScriptExhausted())
	// Output:
	// https://pay.example/abc <nil>
	// do not retry order-2, ask the provider first: timed out
	// true
	// 3 order-3 true
}

func ExampleBuilder_Without() {
	// A provider that cannot refund: the shape of "prove my code copes with one".
	virtual := paymentstest.NewBuilder().
		ID("virtual").
		Without(payments.CapabilityRefund).
		Build()

	fmt.Println(virtual.ID(), payments.Supports(virtual, payments.CapabilityRefund))

	request, err := payments.FullRefund("pay-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = virtual.Refund(request)
	var unsupported *payments.UnsupportedCapabilityError
	fmt.Println(errors.As(err, &unsupported), unsupported.Capability)
	fmt.Println(err)

	// A refused call was never asked of the provider, so it is not logged.
	fmt.Println(len(virtual.Refunds()))
	// Output:
	// virtual false
	// true REFUND
	// Provider "virtual" does not support REFUND
	// 0
}

func ExampleRecording_WillReturnEvent() {
	// Every event has a builder, so a suite can construct any of them.
	header, err := payments.NewHeaderBuilder("evt-1", paymentstest.DefaultID, time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)).
		Acknowledgement("OK").
		Build()
	if err != nil {
		fmt.Println(err)
		return
	}
	succeeded, err := payments.NewPaymentSucceededBuilder(header, "pay-1").MerchantReference("order-1").Build()
	if err != nil {
		fmt.Println(err)
		return
	}

	virtual := paymentstest.NewRecording().
		WillReturnEvent(succeeded).
		WillFailWebhook(&payments.WebhookVerificationError{Message: "bad signature", Provider: paymentstest.DefaultID, Reason: "signature-mismatch"})

	webhook, err := payments.PostWebhook([]byte(`{"ok":true}`), "/payments/callback", map[string]string{"X-Signature": "my-signature"})
	if err != nil {
		fmt.Println(err)
		return
	}

	event, err := virtual.HandleWebhook(webhook)
	fmt.Printf("%T %q %v\n", event, payments.Acknowledgement(event), err)

	_, err = virtual.HandleWebhook(webhook)
	var unverified *payments.WebhookVerificationError
	fmt.Println(errors.As(err, &unverified), unverified.Reason)

	// The call log keeps the webhook as it was received.
	fmt.Println(len(virtual.Webhooks()), virtual.Webhooks()[0].RequestURI())
	// Output:
	// payments.PaymentSucceeded "OK" <nil>
	// true signature-mismatch
	// 2 /payments/callback
}
