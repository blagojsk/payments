package payments_test

import (
	"bytes"
	"maps"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func coreWebhook(headers map[string]string) payments.InboundWebhook {
	return coreMust(payments.PostWebhook([]byte{}, "/webhook", headers))
}

func TestInboundWebhook(t *testing.T) {
	coreRun(t, "header lookup is case-insensitive when stored upper and asked lower", func(t *testing.T) {
		webhook := coreWebhook(map[string]string{"X-Signature": "abc123"})
		value, present := webhook.Header("x-signature")
		coreEqual(t, "present", present, true)
		coreEqual(t, "value", value, "abc123")
	})
	coreRun(t, "header lookup is case-insensitive when stored lower and asked upper", func(t *testing.T) {
		webhook := coreWebhook(map[string]string{"x-signature": "abc123"})
		value, present := webhook.Header("X-Signature")
		coreEqual(t, "present", present, true)
		coreEqual(t, "value", value, "abc123")
	})
	coreRun(t, "an absent header is reported absent, not as an empty value", func(t *testing.T) {
		webhook := coreWebhook(map[string]string{})
		value, present := webhook.Header("X-Missing")
		coreEqual(t, "present", present, false)
		coreEqual(t, "value", value, "")
	})
	// Java treats a header whose value is null as absent. A Go map value cannot be null, so the nearest case is
	// an empty value: the header was sent, with nothing in it, and the caller can tell that from a missing one.
	coreRun(t, "a header present with an empty value is present and empty", func(t *testing.T) {
		webhook := coreWebhook(map[string]string{"X-Signature": ""})
		value, present := webhook.Header("X-Signature")
		coreEqual(t, "present", present, true)
		coreEqual(t, "value", value, "")
	})
	coreRun(t, "a header with an empty name in the source map is dropped", func(t *testing.T) {
		webhook := coreWebhook(map[string]string{"": "orphan", "X-Signature": "abc123"})
		headers := webhook.Headers()
		coreEqual(t, "header count", len(headers), 1)
		coreEqual(t, "X-Signature", headers["X-Signature"], "abc123")
		_, orphaned := webhook.Header("")
		coreEqual(t, "empty name is unreadable", orphaned, false)
	})
	coreRun(t, "a nil headers map is accepted as empty", func(t *testing.T) {
		webhook := coreWebhook(nil)
		coreEqual(t, "header count", len(webhook.Headers()), 0)
		_, present := webhook.Header("X-Signature")
		coreEqual(t, "present", present, false)
	})
	coreRun(t, "the headers are copied on the way in", func(t *testing.T) {
		source := map[string]string{"X-Signature": "abc123"}
		webhook := coreWebhook(source)
		source["X-Signature"] = "tampered"
		source["X-Extra"] = "value"
		coreEqual(t, "X-Signature", webhook.Headers()["X-Signature"], "abc123")
		coreEqual(t, "header count", len(webhook.Headers()), 1)
	})
	coreRun(t, "the headers are copied on the way out, keeping their spelling", func(t *testing.T) {
		webhook := coreWebhook(map[string]string{"X-Signature": "abc123"})
		returned := webhook.Headers()
		returned["X-Signature"] = "tampered"
		delete(returned, "X-Signature")
		returned["X-Extra"] = "value"
		want := map[string]string{"X-Signature": "abc123"}
		if got := webhook.Headers(); !maps.Equal(got, want) {
			t.Errorf("Headers() = %v, want %v", got, want)
		}
	})

	coreRun(t, "the body is copied on the way in", func(t *testing.T) {
		source := []byte("original")
		webhook := coreMust(payments.PostWebhook(source, "/webhook", nil))
		source[0] = 'X'
		if got := webhook.Body(); !bytes.Equal(got, []byte("original")) {
			t.Errorf("Body() = %q, want %q", got, "original")
		}
	})
	coreRun(t, "the body is copied on the way out", func(t *testing.T) {
		webhook := coreMust(payments.PostWebhook([]byte("original"), "/webhook", nil))
		returned := webhook.Body()
		returned[0] = 'X'
		if got := webhook.Body(); !bytes.Equal(got, []byte("original")) {
			t.Errorf("Body() = %q, want %q", got, "original")
		}
	})
	coreRun(t, "BodyString decodes UTF-8 including non-ASCII", func(t *testing.T) {
		text := "плаќање €"
		webhook := coreMust(payments.PostWebhook([]byte(text), "/webhook", nil))
		coreEqual(t, "BodyString", webhook.BodyString(), text)
	})
	coreRun(t, "an empty body is accepted", func(t *testing.T) {
		webhook := coreMust(payments.PostWebhook([]byte{}, "/webhook", nil))
		coreEqual(t, "body length", len(webhook.Body()), 0)
	})

	coreRun(t, "PostWebhook always uses the POST method", func(t *testing.T) {
		coreEqual(t, "Method", coreWebhook(nil).Method(), "POST")
	})
	coreRun(t, "NewInboundWebhook keeps the method and the request URI", func(t *testing.T) {
		webhook := coreMust(payments.NewInboundWebhook("PUT", []byte("x"), "/hooks/a?b=c", nil))
		coreEqual(t, "Method", webhook.Method(), "PUT")
		coreEqual(t, "RequestURI", webhook.RequestURI(), "/hooks/a?b=c")
	})
	coreRun(t, "refuses an absent method", func(t *testing.T) {
		_, err := payments.NewInboundWebhook("", []byte{}, "/webhook", nil)
		coreRefuses(t, err, "method")
	})
	coreRun(t, "refuses an absent body", func(t *testing.T) {
		_, err := payments.NewInboundWebhook("POST", nil, "/webhook", nil)
		coreRefuses(t, err, "body")
	})
	coreRun(t, "refuses an absent request URI", func(t *testing.T) {
		_, err := payments.NewInboundWebhook("POST", []byte{}, "", nil)
		coreRefuses(t, err, "requestUri")
	})

	coreRun(t, "String does not contain the body", func(t *testing.T) {
		secret := "card-number-4111111111111111"
		body := []byte(secret)
		webhook := coreMust(payments.PostWebhook(body, "/webhook", map[string]string{"X-Signature": "abc"}))

		rendered := webhook.String()

		if bytes.Contains([]byte(rendered), body) {
			t.Errorf("String() = %q leaks the body", rendered)
		}
		coreContains(t, "String()", rendered, "method=POST", "bodyBytes=28")
	})
	coreRun(t, "String lists header names lower-cased and sorted, never their values", func(t *testing.T) {
		webhook := coreWebhook(map[string]string{"X-Signature": "secret-value", "Content-Type": "application/json"})
		coreEqual(t, "String", webhook.String(),
			"InboundWebhook[method=POST, requestUri=/webhook, bodyBytes=0, headers=[content-type, x-signature]]")
	})
}
