package bankart

import (
	"strconv"
	"strings"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

// SignatureHeader is the header a notification's signature arrives in. It is not stated in the documentation; it
// was observed on Bankart's Sim connector's callbacks, 2026-10-28, and is the same header as the request direction.
const SignatureHeader = "X-Signature"

// DefaultMaxSkew is how far a notification's Date may be from now; the docs suggest 60 seconds.
const DefaultMaxSkew = 60 * time.Second

// Clock tells the time. The standard library has none, so the client, the verifier and the provider take one
// where Java took a java.time.Clock; tests substitute a fixed one.
type Clock interface{ Now() time.Time }

// ClockFunc adapts a function to a [Clock].
type ClockFunc func() time.Time

// Now calls the function.
func (f ClockFunc) Now() time.Time { return f() }

// SystemClock is the wall clock.
var SystemClock Clock = ClockFunc(time.Now)

// FixedClock always answers t.
func FixedClock(t time.Time) Clock { return ClockFunc(func() time.Time { return t }) }

// NotificationVerifier authenticates an inbound notification before anything acts on it.
//
// The docs specify that the gateway signs every notification with the same shared secret and the same
// five-component scheme as outbound requests, with the values taken from the received request, and that the Date
// should be checked against the current time; they suggest 60 seconds, which is the default here.
//
// Where the docs stop short, this is deliberately strict rather than accommodating:
//
//   - They do not name the header the signature arrives in. The Bankart Sim connector sent it in X-Signature
//     (observed 2026-10-28); [SignatureHeader] is exposed so a caller can read it, and the verifier takes the value
//     rather than the request.
//   - They do not say which URI form is signed. The Sim connector signed the callback's path WITH the query string
//     its callbackUrl carried (observed 2026-10-28), so pass the request URI as path-and-query, exactly as received.
//   - "When no signature is sent with the request, the payload will be hashed using MD5" describes the unsigned
//     case, in which there is nothing to verify. A missing signature is never acceptable here; MD5 exists only for a
//     deployment observed to sign that way.
//
// An unverifiable notification must not advance an order. It is indistinguishable from an attacker telling you a
// payment succeeded.
type NotificationVerifier struct {
	signer  *signing.Signer
	maxSkew time.Duration
	clock   Clock
}

// NewNotificationVerifier verifies with the SHA-512 digest, the default 60 second window and the wall clock.
func NewNotificationVerifier(sharedSecret string) (*NotificationVerifier, error) {
	return NewNotificationVerifierWith(sharedSecret, signing.SHA512, DefaultMaxSkew, SystemClock)
}

// NewNotificationVerifierWith chooses the digest, the accepted clock skew and the clock.
func NewNotificationVerifierWith(sharedSecret string, digest signing.BodyDigest, maxSkew time.Duration, clock Clock) (*NotificationVerifier, error) {
	signer, err := signing.NewSignerWithDigest(sharedSecret, digest)
	if err != nil {
		return nil, err
	}
	if clock == nil {
		return nil, payments.InvalidArgument("clock", "clock must not be null")
	}
	return &NotificationVerifier{signer: signer, maxSkew: maxSkew, clock: clock}, nil
}

// Verify returns a [*SignatureError] if the signature is absent, does not match, or the request's Date is outside
// the accepted window. The signature is compared in constant time.
func (v *NotificationVerifier) Verify(request signing.SignedRequest, presentedSignature string) error {
	if strings.TrimSpace(presentedSignature) == "" {
		return &SignatureError{"Notification carried no " + SignatureHeader + " header"}
	}
	if err := v.requireFreshDate(request.Date()); err != nil {
		return err
	}
	if !v.signer.Verify(request, presentedSignature) {
		return &SignatureError{"Notification signature did not match"}
	}
	return nil
}

// VerifyAndParse verifies first and parses second: nothing should read a payload it has not authenticated.
func (v *NotificationVerifier) VerifyAndParse(request signing.SignedRequest, presentedSignature string) (Notification, error) {
	if err := v.Verify(request, presentedSignature); err != nil {
		return Notification{}, err
	}
	return ParseNotification(request.Body())
}

func (v *NotificationVerifier) requireFreshDate(date string) error {
	sent, ok := ParseHeaderDate(date)
	if !ok {
		return &SignatureError{"Notification Date header is unparseable: " + date}
	}
	skew := v.clock.Now().Sub(sent)
	if skew < 0 {
		skew = -skew
	}
	if skew > v.maxSkew {
		return &SignatureError{"Notification Date " + date + " is " + strconv.FormatInt(int64(skew/time.Second), 10) +
			"s away from now, beyond the " + strconv.FormatInt(int64(v.maxSkew/time.Second), 10) + "s window"}
	}
	return nil
}

// headerDateLayouts are the spellings of the signed Date: RFC 1123 with "GMT" or a numeric offset, and the "UTC"
// the docs' examples print. A one-digit day and a missing weekday are tolerated, as in Java's RFC_1123_DATE_TIME.
var headerDateLayouts = []string{
	"Mon, 02 Jan 2006 15:04:05 MST",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"02 Jan 2006 15:04:05 MST",
	"2 Jan 2006 15:04:05 MST",
	"Mon, 02 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"02 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04:05 -0700",
}

// ParseHeaderDate reads a Date or X-Date value in either accepted spelling. A zone abbreviation other than GMT and
// UTC is refused rather than guessed at.
func ParseHeaderDate(date string) (time.Time, bool) {
	for _, layout := range headerDateLayouts {
		t, err := time.Parse(layout, date)
		if err != nil {
			continue
		}
		if strings.HasSuffix(layout, "MST") {
			// time.Parse keeps "GMT" as the zone's name instead of folding it into UTC, so both spellings are
			// admitted by name, and only at a zero offset.
			if name, offset := t.Zone(); (name != "UTC" && name != "GMT") || offset != 0 {
				continue
			}
		}
		return t.UTC(), true
	}
	return time.Time{}, false
}
