package signing_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/internal/fixtures"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

// The signature is the one part of this library that cannot be debugged from the outside: the gateway's answer to a
// wrong one is "1004 Invalid signature" and nothing else. So these tests pin the documented vector, read from the
// same file the Java HmacSignerTest reads, and each deviation the documentation itself contains.

type clVector struct {
	SharedSecret      string `json:"sharedSecret"`
	ContentType       string `json:"contentType"`
	Date              string `json:"date"`
	Body              string `json:"body"`
	BodySha512Hex     string `json:"bodySha512Hex"`
	RequestURI        string `json:"requestUri"`
	ExpectedSignature string `json:"expectedSignature"`
}

var (
	clVectorOnce sync.Once
	clVectorData clVector
)

func clLoadVector(t *testing.T) clVector {
	t.Helper()
	clVectorOnce.Do(func() {
		if err := json.Unmarshal([]byte(fixtures.Load("bankart/signing-vectors.json")), &clVectorData); err != nil {
			panic(err)
		}
	})
	return clVectorData
}

func clSigner(t *testing.T) (*signing.Signer, clVector) {
	t.Helper()
	v := clLoadVector(t)
	s, err := signing.NewSigner(v.SharedSecret)
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	return s, v
}

func TestSigner(t *testing.T) {
	signer, v := clSigner(t)
	body := []byte(v.Body)

	t.Run("reproduces the shared vector", func(t *testing.T) {
		got := signer.Sign("POST", body, v.ContentType, v.Date, v.RequestURI)
		if got != v.ExpectedSignature {
			t.Fatalf("signature = %q, want %q", got, v.ExpectedSignature)
		}
	})

	t.Run("the body hash is of the compact JSON, not of the docs' pretty-printed rendering", func(t *testing.T) {
		pretty := `{ "merchantTransactionId": "2026-03-14-0004", "amount": "9.99", "currency": "EUR" }`
		if got := signing.SHA512.HashHex(body); got != v.BodySha512Hex {
			t.Fatalf("HashHex(compact) = %q, want %q", got, v.BodySha512Hex)
		}
		if got := signing.SHA512.HashHex([]byte(pretty)); got == v.BodySha512Hex {
			t.Fatal("the pretty-printed body hashes to the vector's digest")
		}
	})

	t.Run("X-Signature is a bare Base64 signature, with no Gateway prefix and no embedded API key", func(t *testing.T) {
		got := signer.Sign("POST", body, v.ContentType, v.Date, v.RequestURI)
		if got != v.ExpectedSignature {
			t.Fatalf("signature = %q, want %q", got, v.ExpectedSignature)
		}
		for _, banned := range []string{"Gateway", ":", "test-api-key"} {
			if strings.Contains(got, banned) {
				t.Errorf("signature %q contains %q", got, banned)
			}
		}
		if !regexp.MustCompile(`^[A-Za-z0-9+/]+={0,2}$`).MatchString(got) {
			t.Errorf("signature %q is not bare Base64", got)
		}
	})

	t.Run("the signed URI carries the substituted API key, not the {apiKey} placeholder", func(t *testing.T) {
		got := signer.Sign("POST", body, v.ContentType, v.Date, "/api/v3/transaction/{apiKey}/debit")
		if got == v.ExpectedSignature {
			t.Fatal("the placeholder URI reproduces the vector's signature")
		}
	})

	t.Run("the message is five components, newline-joined, with no trailing newline", func(t *testing.T) {
		message := signer.CanonicalMessage("POST", body, v.ContentType, v.Date, v.RequestURI)
		want := strings.Join([]string{"POST", v.BodySha512Hex, v.ContentType, v.Date, v.RequestURI}, "\n")
		if message != want {
			t.Fatalf("message = %q, want %q", message, want)
		}
		if strings.Contains(message, "\r") {
			t.Error("message contains a carriage return")
		}
		if strings.HasSuffix(message, "\n") {
			t.Error("message ends with a newline")
		}
		if lines := strings.Split(message, "\n"); len(lines) != 5 {
			t.Errorf("message has %d lines, want 5", len(lines))
		}
	})

	t.Run("API v2's empty additional-headers line is gone", func(t *testing.T) {
		withEmpty := strings.Join([]string{"POST", v.BodySha512Hex, v.ContentType, v.Date, "", v.RequestURI}, "\n")
		if signer.CanonicalMessage("POST", body, v.ContentType, v.Date, v.RequestURI) == withEmpty {
			t.Fatal("the message carries the v2 empty line")
		}
	})

	t.Run("signs from a SignedRequest", func(t *testing.T) {
		request, err := signing.PostRequest(v.Body, v.ContentType, v.Date, v.RequestURI)
		if err != nil {
			t.Fatal(err)
		}
		if got := signer.SignRequest(request); got != v.ExpectedSignature {
			t.Fatalf("SignRequest = %q, want %q", got, v.ExpectedSignature)
		}
	})

	t.Run("verifies its own signature", func(t *testing.T) {
		request, _ := signing.PostRequest(v.Body, v.ContentType, v.Date, v.RequestURI)
		if !signer.Verify(request, v.ExpectedSignature) {
			t.Error("Verify rejected the vector's signature")
		}
		if signer.Verify(request, "not-the-signature") {
			t.Error("Verify accepted a wrong signature")
		}
		if signer.Verify(request, "") {
			t.Error("Verify accepted an absent signature")
		}
	})

	t.Run("Verify rejects a presented signature of the wrong length", func(t *testing.T) {
		request, _ := signing.PostRequest(v.Body, v.ContentType, v.Date, v.RequestURI)
		for name, presented := range map[string]string{
			"truncated by one":  v.ExpectedSignature[:len(v.ExpectedSignature)-1],
			"a prefix":          v.ExpectedSignature[:10],
			"padded with extra": v.ExpectedSignature + "A",
			"doubled":           v.ExpectedSignature + v.ExpectedSignature,
			"one character":     "A",
		} {
			if signer.Verify(request, presented) {
				t.Errorf("%s: Verify accepted a signature of length %d", name, len(presented))
			}
		}
	})

	t.Run("a missing signature never verifies, even for an empty body", func(t *testing.T) {
		request, err := signing.NewSignedRequest("GET", []byte{}, v.ContentType, v.Date, v.RequestURI)
		if err != nil {
			t.Fatal(err)
		}
		if signer.Verify(request, "") {
			t.Error("Verify accepted an empty presented signature")
		}
		if !signer.Verify(request, signer.SignRequest(request)) {
			t.Error("Verify rejected the genuine signature of an empty body")
		}
	})

	t.Run("a single changed byte anywhere changes the signature", func(t *testing.T) {
		variants := map[string]string{
			"method":      signer.Sign("GET", body, v.ContentType, v.Date, v.RequestURI),
			"body":        signer.Sign("POST", []byte("{}"), v.ContentType, v.Date, v.RequestURI),
			"contentType": signer.Sign("POST", body, "application/json", v.Date, v.RequestURI),
			"date":        signer.Sign("POST", body, v.ContentType, "Tue, 14 Jul 2026 13:15:04 UTC", v.RequestURI),
			"uri":         signer.Sign("POST", body, v.ContentType, v.Date, "/api/v3/transaction/test-api-key/refund"),
		}
		for component, signature := range variants {
			if signature == v.ExpectedSignature {
				t.Errorf("changing the %s did not change the signature", component)
			}
		}
	})

	t.Run("different secrets produce different signatures", func(t *testing.T) {
		other, err := signing.NewSigner("another-secret")
		if err != nil {
			t.Fatal(err)
		}
		if other.Sign("POST", body, v.ContentType, v.Date, v.RequestURI) == v.ExpectedSignature {
			t.Fatal("another secret reproduces the vector's signature")
		}
	})

	t.Run("the signature is Base64 of the raw MAC, not of its hex", func(t *testing.T) {
		decoded, err := base64.StdEncoding.DecodeString(v.ExpectedSignature)
		if err != nil {
			t.Fatal(err)
		}
		if len(decoded) != 64 {
			t.Fatalf("decoded signature is %d bytes, want 64", len(decoded))
		}
	})
}

func TestFormatDate(t *testing.T) {
	t.Run("formats dates as IMF-fixdate", func(t *testing.T) {
		instant := time.Date(2026, time.July, 14, 13, 15, 3, 0, time.UTC)
		if got := signing.FormatDate(instant); got != "Tue, 14 Jul 2026 13:15:03 GMT" {
			t.Fatalf("FormatDate = %q", got)
		}
	})
	t.Run("converts a zone to UTC before formatting", func(t *testing.T) {
		zone := time.FixedZone("CEST", 2*60*60)
		instant := time.Date(2026, time.July, 14, 15, 15, 3, 0, zone)
		if got := signing.FormatDate(instant); got != "Tue, 14 Jul 2026 13:15:03 GMT" {
			t.Fatalf("FormatDate = %q", got)
		}
	})
	t.Run("drops sub-second precision", func(t *testing.T) {
		instant := time.Date(2026, time.July, 14, 13, 15, 3, 999_000_000, time.UTC)
		if got := signing.FormatDate(instant); got != "Tue, 14 Jul 2026 13:15:03 GMT" {
			t.Fatalf("FormatDate = %q", got)
		}
	})
}

func TestBodyDigest(t *testing.T) {
	signer, v := clSigner(t)
	body := []byte(v.Body)

	t.Run("MD5 body digest is available for legacy deployments", func(t *testing.T) {
		legacy, err := signing.NewSignerWithDigest(v.SharedSecret, signing.MD5)
		if err != nil {
			t.Fatal(err)
		}
		message := legacy.CanonicalMessage("POST", body, v.ContentType, v.Date, v.RequestURI)
		md5Hex := signing.MD5.HashHex(body)
		if !strings.Contains(message, md5Hex) {
			t.Errorf("message %q does not contain the MD5 digest %q", message, md5Hex)
		}
		if strings.Contains(message, v.BodySha512Hex) {
			t.Error("the MD5 message contains the SHA-512 digest")
		}
		if legacy.Sign("POST", body, v.ContentType, v.Date, v.RequestURI) ==
			signer.Sign("POST", body, v.ContentType, v.Date, v.RequestURI) {
			t.Error("MD5 and SHA-512 signers agree")
		}
	})

	t.Run("the MD5 digest of a known string is the textbook value", func(t *testing.T) {
		if got := signing.MD5.HashHex([]byte("")); got != "d41d8cd98f00b204e9800998ecf8427e" {
			t.Fatalf("MD5 of the empty string = %q", got)
		}
		if got := signing.MD5.HashHex([]byte("abc")); got != "900150983cd24fb0d6963f7d28e17f72" {
			t.Fatalf("MD5 of abc = %q", got)
		}
	})

	t.Run("the SHA-512 digest of a known string is the textbook value", func(t *testing.T) {
		want := "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd" +
			"454d4423643ce80e2a9ac94fa54ca49f"
		if got := signing.SHA512.HashHex([]byte("abc")); got != want {
			t.Fatalf("SHA-512 of abc = %q", got)
		}
	})

	t.Run("digests are named after the Java constants", func(t *testing.T) {
		if signing.SHA512.String() != "SHA512" || signing.MD5.String() != "MD5" {
			t.Fatalf("names = %q, %q", signing.SHA512, signing.MD5)
		}
	})
}

func TestSignerConstruction(t *testing.T) {
	t.Run("rejects an absent or empty secret", func(t *testing.T) {
		if _, err := signing.NewSigner(""); !errors.Is(err, signing.ErrInvalid) {
			t.Errorf("NewSigner(\"\") err = %v, want ErrInvalid", err)
		} else if !strings.Contains(err.Error(), "sharedSecret") {
			t.Errorf("message %q does not name sharedSecret", err)
		}
		if _, err := signing.NewSignerWithDigest("", signing.MD5); !errors.Is(err, signing.ErrInvalid) {
			t.Errorf("NewSignerWithDigest(\"\") err = %v, want ErrInvalid", err)
		}
	})
}

func TestSignedRequest(t *testing.T) {
	signer, v := clSigner(t)

	t.Run("rejects missing components", func(t *testing.T) {
		_, err := signing.NewSignedRequest("POST", nil, v.ContentType, v.Date, v.RequestURI)
		if !errors.Is(err, signing.ErrInvalid) {
			t.Fatalf("err = %v, want ErrInvalid", err)
		}
		if !strings.Contains(err.Error(), "body") {
			t.Errorf("message %q does not name body", err)
		}
		if _, err := signing.NewSignedRequest("POST", []byte{}, v.ContentType, v.Date, v.RequestURI); err != nil {
			t.Errorf("an empty body is legal, got %v", err)
		}
	})

	t.Run("exposes the five components it was built from", func(t *testing.T) {
		request, err := signing.NewSignedRequest("PUT", []byte("payload"), "text/plain", "a date", "/a/path?q=1")
		if err != nil {
			t.Fatal(err)
		}
		if request.Method() != "PUT" || string(request.Body()) != "payload" || request.ContentType() != "text/plain" ||
			request.Date() != "a date" || request.RequestURI() != "/a/path?q=1" {
			t.Fatalf("accessors disagree: %q %q %q %q %q", request.Method(), request.Body(), request.ContentType(),
				request.Date(), request.RequestURI())
		}
	})

	t.Run("PostRequest is a POST with a text body", func(t *testing.T) {
		request, err := signing.PostRequest(v.Body, v.ContentType, v.Date, v.RequestURI)
		if err != nil {
			t.Fatal(err)
		}
		if request.Method() != "POST" || string(request.Body()) != v.Body {
			t.Fatalf("method %q body %q", request.Method(), request.Body())
		}
	})

	t.Run("SignedRequest copies the body so a later mutation cannot change what was signed", func(t *testing.T) {
		mutable := []byte(v.Body)
		request, err := signing.NewSignedRequest("POST", mutable, v.ContentType, v.Date, v.RequestURI)
		if err != nil {
			t.Fatal(err)
		}

		mutable[0] = 'X'

		if got := signer.SignRequest(request); got != v.ExpectedSignature {
			t.Fatalf("signature after mutating the input = %q, want the published one", got)
		}
	})

	t.Run("Body returns a fresh copy each time", func(t *testing.T) {
		request, _ := signing.PostRequest(v.Body, v.ContentType, v.Date, v.RequestURI)

		first := request.Body()
		first[0] = 'X'

		if got := request.Body(); string(got) != v.Body {
			t.Fatalf("mutating a returned body changed the request to %q", got)
		}
		if got := signer.SignRequest(request); got != v.ExpectedSignature {
			t.Fatalf("signature after mutating a returned body = %q", got)
		}
	})
}
