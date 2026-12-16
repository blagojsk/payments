package bankart_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/internal/fixtures"
	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

// Verification is the security boundary of the callback: without it, anyone who learns a callback URL can declare a
// payment successful. These tests hold that boundary shut on every axis the documentation names.

const (
	clSecret      = "test-shared-secret"
	clContentType = "application/json; charset=utf-8"
	clCallbackURI = "/payments/bankart/callback"
)

var clNow = time.Date(2026, time.July, 14, 13, 15, 3, 0, time.UTC)

func clDate(t time.Time) string { return signing.FormatDate(t) }

func clVerifier(t *testing.T) *bankart.NotificationVerifier {
	t.Helper()
	verifier, err := bankart.NewNotificationVerifierWith(clSecret, signing.SHA512, 60*time.Second, bankart.FixedClock(clNow))
	if err != nil {
		t.Fatal(err)
	}
	return verifier
}

func clPost(t *testing.T, body, date, uri string) signing.SignedRequest {
	t.Helper()
	request, err := signing.PostRequest(body, clContentType, date, uri)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func clSignatureFor(t *testing.T, request signing.SignedRequest) string {
	t.Helper()
	return clSignWith(t, clSecret, signing.SHA512, request)
}

func clSignWith(t *testing.T, secret string, digest signing.BodyDigest, request signing.SignedRequest) string {
	t.Helper()
	signer, err := signing.NewSignerWithDigest(secret, digest)
	if err != nil {
		t.Fatal(err)
	}
	return signer.SignRequest(request)
}

func clWantSignatureError(t *testing.T, err error, messagePart string) {
	t.Helper()
	var signature *bankart.SignatureError
	if !errors.As(err, &signature) {
		t.Fatalf("err = %v (%T), want *bankart.SignatureError", err, err)
	}
	if !errors.Is(err, bankart.ErrBankart) {
		t.Errorf("%v does not match ErrBankart", err)
	}
	if !strings.Contains(err.Error(), messagePart) {
		t.Errorf("message %q does not contain %q", err.Error(), messagePart)
	}
}

func TestNotificationVerifier(t *testing.T) {
	verifier := clVerifier(t)
	body := fixtures.Bankart("notification-success.json")

	t.Run("accepts a genuine notification", func(t *testing.T) {
		request := clPost(t, body, clDate(clNow), clCallbackURI)

		if err := verifier.Verify(request, clSignatureFor(t, request)); err != nil {
			t.Fatalf("Verify: %v", err)
		}
	})

	t.Run("parses only after verifying", func(t *testing.T) {
		request := clPost(t, body, clDate(clNow), clCallbackURI)

		notification, err := verifier.VerifyAndParse(request, clSignatureFor(t, request))
		if err != nil {
			t.Fatalf("VerifyAndParse: %v", err)
		}

		if notification.UUID != "7f3c91e2a4d05b8e6c15" {
			t.Errorf("UUID = %q", notification.UUID)
		}
		if !notification.IsSuccess() {
			t.Error("the notification is not a success")
		}
	})

	t.Run("an unverifiable notification is never parsed", func(t *testing.T) {
		request := clPost(t, body, clDate(clNow), clCallbackURI)

		notification, err := verifier.VerifyAndParse(request, "forged")

		clWantSignatureError(t, err, "did not match")
		if notification.UUID != "" {
			t.Errorf("a rejected notification still produced UUID %q", notification.UUID)
		}
	})

	t.Run("a verified notification with a malformed payload is a NotificationError", func(t *testing.T) {
		request := clPost(t, "not json", clDate(clNow), clCallbackURI)

		_, err := verifier.VerifyAndParse(request, clSignatureFor(t, request))

		var parse *bankart.NotificationError
		if !errors.As(err, &parse) {
			t.Fatalf("err = %v (%T), want *bankart.NotificationError", err, err)
		}
	})

	t.Run("a body edited after signing is rejected", func(t *testing.T) {
		genuine := clPost(t, body, clDate(clNow), clCallbackURI)
		signature := clSignatureFor(t, genuine)
		tampered := clPost(t, strings.Replace(body, `"9.99"`, `"0.01"`, 1), clDate(clNow), clCallbackURI)

		clWantSignatureError(t, verifier.Verify(tampered, signature), "did not match")
	})

	t.Run("a payload signed with someone else's secret is rejected", func(t *testing.T) {
		request := clPost(t, body, clDate(clNow), clCallbackURI)
		forged := clSignWith(t, "attacker-secret", signing.SHA512, request)

		clWantSignatureError(t, verifier.Verify(request, forged), "did not match")
	})

	t.Run("rejects a missing signature", func(t *testing.T) {
		request := clPost(t, body, clDate(clNow), clCallbackURI)

		clWantSignatureError(t, verifier.Verify(request, ""), bankart.SignatureHeader)
		clWantSignatureError(t, verifier.Verify(request, "   "), bankart.SignatureHeader)
	})

	t.Run("a signature of only a no-break space is a missing header", func(t *testing.T) {
		request := clPost(t, body, clDate(clNow), clCallbackURI)

		clWantSignatureError(t, verifier.Verify(request, "\u00a0"), "carried no "+bankart.SignatureHeader+" header")
	})

	t.Run("rejects a presented signature of the wrong length", func(t *testing.T) {
		request := clPost(t, body, clDate(clNow), clCallbackURI)
		genuine := clSignatureFor(t, request)

		clWantSignatureError(t, verifier.Verify(request, genuine[:len(genuine)-4]), "did not match")
		clWantSignatureError(t, verifier.Verify(request, genuine+genuine), "did not match")
	})

	t.Run("a correctly signed but stale notification is rejected, closing the replay window", func(t *testing.T) {
		stale := clDate(clNow.Add(-5 * time.Minute))
		request := clPost(t, body, stale, clCallbackURI)

		clWantSignatureError(t, verifier.Verify(request, clSignatureFor(t, request)), "beyond the 60s window")
	})

	t.Run("rejects a date from the future", func(t *testing.T) {
		future := clDate(clNow.Add(5 * time.Minute))
		request := clPost(t, body, future, clCallbackURI)

		clWantSignatureError(t, verifier.Verify(request, clSignatureFor(t, request)), "beyond the 60s window")
	})

	t.Run("the window edges: sixty seconds is accepted and sixty-one is not", func(t *testing.T) {
		for _, skew := range []time.Duration{60 * time.Second, -60 * time.Second} {
			request := clPost(t, body, clDate(clNow.Add(skew)), clCallbackURI)
			if err := verifier.Verify(request, clSignatureFor(t, request)); err != nil {
				t.Errorf("skew %v: %v", skew, err)
			}
		}
		for _, skew := range []time.Duration{61 * time.Second, -61 * time.Second} {
			request := clPost(t, body, clDate(clNow.Add(skew)), clCallbackURI)
			clWantSignatureError(t, verifier.Verify(request, clSignatureFor(t, request)), "beyond the 60s window")
		}
	})

	t.Run("accepts a date inside the window", func(t *testing.T) {
		request := clPost(t, body, clDate(clNow.Add(-45*time.Second)), clCallbackURI)

		if err := verifier.Verify(request, clSignatureFor(t, request)); err != nil {
			t.Fatalf("Verify: %v", err)
		}
	})

	t.Run("the docs print UTC where RFC 7231 says GMT, so both spellings parse", func(t *testing.T) {
		request := clPost(t, body, "Tue, 14 Jul 2026 13:15:03 UTC", clCallbackURI)

		if err := verifier.Verify(request, clSignatureFor(t, request)); err != nil {
			t.Fatalf("Verify: %v", err)
		}
	})

	t.Run("rejects an unparseable date", func(t *testing.T) {
		request := clPost(t, body, "yesterday afternoon", clCallbackURI)

		clWantSignatureError(t, verifier.Verify(request, clSignatureFor(t, request)), "unparseable")
	})

	t.Run("a callback URL carrying query parameters signs path-and-query", func(t *testing.T) {
		withQuery := clCallbackURI + "?orderId=42"
		request := clPost(t, body, clDate(clNow), withQuery)
		signature := clSignatureFor(t, request)

		if err := verifier.Verify(request, signature); err != nil {
			t.Fatalf("Verify: %v", err)
		}
		pathOnly := clPost(t, body, clDate(clNow), clCallbackURI)
		clWantSignatureError(t, verifier.Verify(pathOnly, signature), "did not match")
	})

	t.Run("supports the legacy MD5 body digest", func(t *testing.T) {
		legacy, err := bankart.NewNotificationVerifierWith(clSecret, signing.MD5, 60*time.Second, bankart.FixedClock(clNow))
		if err != nil {
			t.Fatal(err)
		}
		request := clPost(t, body, clDate(clNow), clCallbackURI)
		md5Signature := clSignWith(t, clSecret, signing.MD5, request)

		if err := legacy.Verify(request, md5Signature); err != nil {
			t.Fatalf("legacy Verify: %v", err)
		}
		clWantSignatureError(t, verifier.Verify(request, md5Signature), "did not match")
	})

	t.Run("defaults to a sixty second window against the system clock", func(t *testing.T) {
		defaults, err := bankart.NewNotificationVerifier(clSecret)
		if err != nil {
			t.Fatal(err)
		}
		now := clDate(time.Now())
		request := clPost(t, body, now, clCallbackURI)

		if err := defaults.Verify(request, clSignatureFor(t, request)); err != nil {
			t.Fatalf("Verify: %v", err)
		}
		if bankart.DefaultMaxSkew != 60*time.Second {
			t.Errorf("DefaultMaxSkew = %v", bankart.DefaultMaxSkew)
		}
		stale := clPost(t, body, clDate(time.Now().Add(-5*time.Minute)), clCallbackURI)
		clWantSignatureError(t, defaults.Verify(stale, clSignatureFor(t, stale)), "beyond the 60s window")
	})

	t.Run("a custom window is honoured", func(t *testing.T) {
		wide, err := bankart.NewNotificationVerifierWith(clSecret, signing.SHA512, 10*time.Minute, bankart.FixedClock(clNow))
		if err != nil {
			t.Fatal(err)
		}
		request := clPost(t, body, clDate(clNow.Add(-5*time.Minute)), clCallbackURI)

		if err := wide.Verify(request, clSignatureFor(t, request)); err != nil {
			t.Fatalf("Verify: %v", err)
		}
		clWantSignatureError(t, verifier.Verify(request, clSignatureFor(t, request)), "beyond the 60s window")
	})

	t.Run("rejects missing constructor arguments", func(t *testing.T) {
		_, err := bankart.NewNotificationVerifierWith(clSecret, signing.SHA512, time.Second, nil)
		if !errors.Is(err, payments.ErrInvalidArgument) || !strings.Contains(err.Error(), "clock") {
			t.Errorf("nil clock: err = %v", err)
		}
		_, err = bankart.NewNotificationVerifier("")
		if !errors.Is(err, signing.ErrInvalid) {
			t.Errorf("empty secret: err = %v", err)
		}
		_, err = bankart.NewNotificationVerifierWith("", signing.SHA512, time.Second, bankart.FixedClock(clNow))
		if !errors.Is(err, signing.ErrInvalid) {
			t.Errorf("empty secret with options: err = %v", err)
		}
	})

	t.Run("the signature header is X-Signature", func(t *testing.T) {
		if bankart.SignatureHeader != "X-Signature" {
			t.Fatalf("SignatureHeader = %q", bankart.SignatureHeader)
		}
	})
}

func TestClocks(t *testing.T) {
	t.Run("a fixed clock always answers the same instant", func(t *testing.T) {
		clock := bankart.FixedClock(clNow)

		if first, second := clock.Now(), clock.Now(); !first.Equal(clNow) || !second.Equal(clNow) {
			t.Fatalf("Now() = %v", clock.Now())
		}
	})
	t.Run("the system clock moves with the wall clock", func(t *testing.T) {
		before := time.Now()
		got := bankart.SystemClock.Now()
		after := time.Now()

		if got.Before(before) || got.After(after) {
			t.Fatalf("Now() = %v, outside [%v, %v]", got, before, after)
		}
	})
}

func TestParseHeaderDate(t *testing.T) {
	want := time.Date(2026, time.July, 14, 13, 15, 3, 0, time.UTC)

	accepted := []struct{ name, date string }{
		{"GMT", "Tue, 14 Jul 2026 13:15:03 GMT"},
		{"UTC, as the docs print it", "Tue, 14 Jul 2026 13:15:03 UTC"},
		{"a numeric offset of zero", "Tue, 14 Jul 2026 13:15:03 +0000"},
		{"a positive numeric offset", "Tue, 14 Jul 2026 15:15:03 +0200"},
		{"a negative numeric offset", "Tue, 14 Jul 2026 06:15:03 -0700"},
		{"a missing weekday", "14 Jul 2026 13:15:03 GMT"},
		{"a missing weekday with an offset", "14 Jul 2026 15:15:03 +0200"},
	}
	for _, c := range accepted {
		t.Run("reads "+c.name, func(t *testing.T) {
			got, ok := bankart.ParseHeaderDate(c.date)
			if !ok {
				t.Fatalf("ParseHeaderDate(%q) refused", c.date)
			}
			if !got.Equal(want) || got.Location() != time.UTC {
				t.Fatalf("ParseHeaderDate(%q) = %v, want %v in UTC", c.date, got, want)
			}
		})
	}

	t.Run("reads a one-digit day", func(t *testing.T) {
		for _, date := range []string{"Sat, 1 Aug 2020 13:15:03 GMT", "Sat, 1 Aug 2020 13:15:03 +0000", "1 Aug 2020 13:15:03 UTC"} {
			got, ok := bankart.ParseHeaderDate(date)
			if !ok {
				t.Fatalf("ParseHeaderDate(%q) refused", date)
			}
			if !got.Equal(time.Date(2020, time.August, 1, 13, 15, 3, 0, time.UTC)) {
				t.Errorf("ParseHeaderDate(%q) = %v", date, got)
			}
		}
	})

	t.Run("round-trips what FormatDate writes", func(t *testing.T) {
		got, ok := bankart.ParseHeaderDate(signing.FormatDate(clNow))
		if !ok || !got.Equal(clNow) {
			t.Fatalf("round trip = %v, %v", got, ok)
		}
	})

	t.Run("rejects a zone abbreviation other than GMT and UTC", func(t *testing.T) {
		for _, date := range []string{
			"Tue, 14 Jul 2026 13:15:03 PST",
			"Tue, 14 Jul 2026 13:15:03 EST",
			"Tue, 14 Jul 2026 13:15:03 CEST",
		} {
			if got, ok := bankart.ParseHeaderDate(date); ok {
				t.Errorf("ParseHeaderDate(%q) = %v, want a refusal", date, got)
			}
		}
	})

	t.Run("rejects garbage", func(t *testing.T) {
		for _, date := range []string{
			"", "yesterday afternoon", "2026-07-14T13:15:03Z", "Tue, 32 Jul 2026 13:15:03 GMT",
			"Tue, 14 Jul 2026 25:15:03 GMT", "Tue, 14 Jul 2026 13:15 GMT", "1784034903",
		} {
			if got, ok := bankart.ParseHeaderDate(date); ok {
				t.Errorf("ParseHeaderDate(%q) = %v, want a refusal", date, got)
			}
		}
	})
}
