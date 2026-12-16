// Package signing is Bankart's request signature: HMAC-SHA512 over five newline-joined components, Base64 of the
// raw MAC bytes. The same scheme signs outbound requests and authenticates inbound notifications.
//
// The message is
//
//	METHOD \n sha512hex(body) \n Content-Type \n Date \n request-URI
//
// with a bare \n (no carriage return), no trailing newline, and, unlike API v2, no empty line for additional
// headers.
//
// Two details are worth stating because the published worked example gets them wrong, and both are pinned by
// tests against the shared vector in testdata/bankart/signing-vectors.json:
//
//   - The body that is hashed is the exact byte sequence transmitted. The docs render their example body
//     pretty-printed, but the hash they publish is of the compact form, so a signer that hashes anything other
//     than the bytes it is about to write produces a valid-looking signature the gateway rejects.
//   - The request URI carries the substituted API key. The docs' concatenation block prints the literal
//     /api/v3/transaction/{apiKey}/debit, yet their published signature only reproduces from
//     the URI with the API key substituted.
package signing

import (
	"crypto/hmac"
	"crypto/md5" //nolint:gosec // retained only for legacy notification handling, see BodyDigest
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
)

// ErrInvalid is matched by every refusal this package raises for a missing component.
var ErrInvalid = errors.New("invalid signing input")

// BodyDigest is the hash applied to the request body before it enters the signature message.
//
// The API reference specifies SHA-512 and notes that "in previous versions this is MD5 instead". MD5 is retained
// only because the notification chapter still refers to it.
type BodyDigest int

// The digests.
const (
	// SHA512 is the digest of API v3.
	SHA512 BodyDigest = iota
	// MD5 is superseded by SHA512 and present only for legacy notification handling: use SHA512 unless a
	// deployment is observed to sign with MD5. Java marks it @Deprecated; a Go deprecation marker would make every
	// legitimate use trip the linter, so the warning lives here instead.
	MD5
)

// HashHex is the digest of body as lower-case hex, the form the documented worked example hashes to.
func (d BodyDigest) HashHex(body []byte) string {
	if d == MD5 {
		sum := md5.Sum(body) //nolint:gosec // see BodyDigest
		return hex.EncodeToString(sum[:])
	}
	sum := sha512.Sum512(body)
	return hex.EncodeToString(sum[:])
}

// String is the Java constant's name.
func (d BodyDigest) String() string {
	if d == MD5 {
		return "MD5"
	}
	return "SHA512"
}

// SignedRequest is the five signed components of one HTTP request.
//
// The same shape serves both directions: outbound, this library fills it in; inbound, a merchant fills it in from
// the notification request it received, which is exactly what the docs prescribe ("instead of defining the various
// values ... you must take them out of the HTTP request you received from us").
type SignedRequest struct {
	method      string
	body        []byte
	contentType string
	date        string
	requestURI  string
}

// NewSignedRequest copies body so a later mutation cannot change what was signed. The body must not be nil (an
// empty one is legal); the string components are taken as given, since Java refused only a null and Go has none.
func NewSignedRequest(method string, body []byte, contentType, date, requestURI string) (SignedRequest, error) {
	if body == nil {
		return SignedRequest{}, missing("body")
	}
	return SignedRequest{method, slices.Clone(body), contentType, date, requestURI}, nil
}

// PostRequest is a POST with a text body.
func PostRequest(body, contentType, date, requestURI string) (SignedRequest, error) {
	return NewSignedRequest("POST", []byte(body), contentType, date, requestURI)
}

// Method is the HTTP method.
func (r SignedRequest) Method() string { return r.method }

// Body returns a copy of the signed body.
func (r SignedRequest) Body() []byte { return slices.Clone(r.body) }

// ContentType is the Content-Type header value that was signed.
func (r SignedRequest) ContentType() string { return r.contentType }

// Date is the Date header value that was signed.
func (r SignedRequest) Date() string { return r.date }

// RequestURI is the path, plus the query string if any, that was signed.
func (r SignedRequest) RequestURI() string { return r.requestURI }

func missing(name string) error { return &invalidError{name + " must not be null"} }

type invalidError struct{ message string }

func (e *invalidError) Error() string        { return e.message }
func (e *invalidError) Is(target error) bool { return target == ErrInvalid }

// Signer signs and verifies with one connector's shared secret.
type Signer struct {
	secret []byte
	digest BodyDigest
}

// NewSigner uses the API v3 SHA-512 body digest. The secret must not be empty.
func NewSigner(sharedSecret string) (*Signer, error) {
	return NewSignerWithDigest(sharedSecret, SHA512)
}

// NewSignerWithDigest is for a deployment observed to sign with another digest.
func NewSignerWithDigest(sharedSecret string, digest BodyDigest) (*Signer, error) {
	if sharedSecret == "" {
		return nil, &invalidError{"sharedSecret must not be empty"}
	}
	return &Signer{secret: []byte(sharedSecret), digest: digest}, nil
}

// imfFixdate is RFC 7231 IMF-fixdate, which is what the Date header must carry. The API reference's signature
// example prints a "UTC" suffix instead of "GMT"; that is a formatting slip in the docs, and immaterial either way
// because the signature covers whatever string the header holds. The only hard requirement is that the two agree.
const imfFixdate = "Mon, 02 Jan 2006 15:04:05 GMT"

// FormatDate renders t as an IMF-fixdate in UTC.
func FormatDate(t time.Time) string { return t.UTC().Format(imfFixdate) }

// CanonicalMessage is the exact string fed to the MAC. It is exposed because when a signature is rejected this is
// the only thing worth comparing against the gateway's own view.
func (s *Signer) CanonicalMessage(method string, body []byte, contentType, date, requestURI string) string {
	return strings.Join([]string{method, s.digest.HashHex(body), contentType, date, requestURI}, "\n")
}

// Sign is the Base64 of the HMAC-SHA512 of the canonical message.
func (s *Signer) Sign(method string, body []byte, contentType, date, requestURI string) string {
	mac := hmac.New(sha512.New, s.secret)
	mac.Write([]byte(s.CanonicalMessage(method, body, contentType, date, requestURI)))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// SignRequest signs a [SignedRequest].
func (s *Signer) SignRequest(r SignedRequest) string {
	return s.Sign(r.method, r.body, r.contentType, r.date, r.requestURI)
}

// Verify compares a signature we did not produce with the one we compute, in constant time, so that a mismatching
// prefix cannot be found one byte at a time by timing the rejections. A missing signature never verifies.
func (s *Signer) Verify(r SignedRequest, presented string) bool {
	if presented == "" {
		return false
	}
	return hmac.Equal([]byte(s.SignRequest(r)), []byte(presented))
}
