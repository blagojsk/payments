package sim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/internal/jsonx"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
)

const (
	// signatureProbeSkew is wide enough that a slow sim connector delivery is still checked for its signature: the
	// date window is a separate question, reported on its own, and should not hide whether the signature itself
	// matches.
	signatureProbeSkew = 24 * time.Hour

	// maxCallbackBytes bounds what the listener reads from one request. A callback is kilobytes; the listener is
	// reachable from a public tunnel, so it does not read without limit.
	maxCallbackBytes = 1 << 20

	// abbreviateAt is how many characters of a field's value a report prints.
	abbreviateAt = 200

	captureFileMode = 0o600
	captureDirMode  = 0o700
)

// fieldsOfInterest are the top-level callback fields the report names one by one.
var fieldsOfInterest = []string{
	"message", "code", "errorMessage", "errorCode", "referenceUuid", "referenceTransactionId",
	"transactionType", "amount", "returnData",
}

// CallbackRecorder records whatever arrives at the callback URL and reports what it settles.
//
// It is a probe, not a consumer. It answers OK to everything, verified or not, because the point is to observe
// the gateway's behaviour without a retry storm - the opposite of what a real consumer must do, which is to
// acknowledge only a verified, durably recorded notification.
//
// Each request is written, report and raw body, to a file in the environment's capture directory and the report
// is echoed to the output writer. The capture directory is never inside a git working tree
// ([LoadEnvironment] refuses one); captured traffic is never committed. A failure to write the capture is
// reported on the output and does not change the answer.
//
// Safe for concurrent use.
type CallbackRecorder struct {
	env      Environment
	clock    bankart.Clock
	out      io.Writer
	outMu    sync.Mutex
	sequence atomic.Int64
}

// NewCallbackRecorder builds a recorder that verifies with env's shared secret, stamps with clock and prints
// to out.
func NewCallbackRecorder(env Environment, clock bankart.Clock, out io.Writer) *CallbackRecorder {
	return &CallbackRecorder{env: env, clock: clock, out: out}
}

// Serve creates the capture directory and serves the recorder on ln until ctx is done, then shuts down
// gracefully and returns nil. It closes ln on every path.
//
// The caller chooses the listener. The run listens on loopback only: a tunnel to the listen port reaches it from
// the same machine, and a probe that answers OK to every request has no business on a LAN address.
func (r *CallbackRecorder) Serve(ctx context.Context, ln net.Listener) error {
	if err := os.MkdirAll(r.env.CaptureDir, captureDirMode); err != nil {
		_ = ln.Close()
		return fmt.Errorf("create the capture directory: %w", err)
	}
	captureDir := r.env.CaptureDir
	if abs, err := filepath.Abs(captureDir); err == nil {
		captureDir = abs
	}
	r.printf("Listening on %s; captures go to %s. Ctrl-C to stop.\n", ln.Addr(), captureDir)

	server := &http.Server{Handler: r.Handler(), ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- server.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := server.Shutdown(shutdownCtx)
	<-served
	return err
}

// Handler is the recorder as an [http.Handler], for a caller that serves it itself.
func (r *CallbackRecorder) Handler() http.Handler { return http.HandlerFunc(r.handle) }

func (r *CallbackRecorder) handle(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, maxCallbackBytes))
	if err != nil {
		status := http.StatusBadRequest
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		r.printf("(request body not read: %v)\n\n", err)
		http.Error(w, "request body not read", status)
		return
	}
	now := r.clock.Now()
	report := Analyse(req.Method, req.URL.EscapedPath(), req.URL.RawQuery, req.Header, body, r.env.SharedSecret, r.clock)

	stamp := strings.Replace(now.UTC().Format("20060102-150405.000"), ".", "-", 1)
	file := filepath.Join(r.env.CaptureDir, stamp+"-"+strconv.FormatInt(r.sequence.Add(1), 10)+".txt")
	if err := os.WriteFile(file, []byte(report+"\n--- raw body ---\n"+string(body)), captureFileMode); err != nil {
		r.printf("%s\n(capture failed: %v)\n\n", report, err)
	} else {
		abs, absErr := filepath.Abs(file)
		if absErr != nil {
			abs = file
		}
		r.printf("%s\n(captured to %s)\n\n", report, abs)
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, bankart.NotificationAcknowledgement)
}

func (r *CallbackRecorder) printf(format string, args ...any) {
	r.outMu.Lock()
	defer r.outMu.Unlock()
	_, _ = fmt.Fprintf(r.out, format, args...)
}

// Analyse reads one request for every README open question a callback can answer, and returns the report.
//
// rawPath and rawQuery are the request URI exactly as received (rawQuery empty when there was none), and headers
// are looked up without regard to the case of their names. The report names:
//
//   - the body's format (Q1): JSON or XML, from the Content-Type and the first character;
//   - the signature (Q4): which header carries it, whether path-and-query or path alone was signed, and with
//     which body digest, by trying every combination and reporting only the matches, and whether the
//     library's default verifier accepts it as delivered;
//   - the callback's fields (Q7 and the error-field names): each field of interest with its JSON type and value,
//     every top-level key, and what the library's own parser makes of the body.
//
// An empty body is reported as such: it is a browser return, or something other than a callback.
func Analyse(method, rawPath, rawQuery string, headers http.Header, body []byte, sharedSecret string, clock bankart.Clock) string {
	if body == nil {
		body = []byte{}
	}
	var out strings.Builder
	pathAndQuery := rawPath
	if rawQuery != "" {
		pathAndQuery = rawPath + "?" + rawQuery
	}
	out.WriteString("=== " + method + " " + pathAndQuery + " at " + clock.Now().UTC().Format(time.RFC3339Nano) + " ===\n")

	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	for _, name := range names {
		value := strings.Join(headers[name], ", ")
		if strings.EqualFold(name, "Authorization") {
			value = "(redacted)"
		}
		out.WriteString("header " + name + ": " + value + "\n")
	}

	text := strings.TrimSpace(string(body))
	if text == "" {
		out.WriteString("[body] empty: a browser return, or something other than a callback\n")
		return out.String()
	}
	first, _ := utf8.DecodeRuneInString(text)
	format := "neither"
	switch first {
	case '<':
		format = "XML"
	case '{':
		format = "JSON"
	}
	out.WriteString("[Q1 JSON or XML] Content-Type " + orAbsent(firstHeader(headers, "Content-Type")) +
		"; body starts with '" + string(first) + "' -> " + format + "\n")

	reportSignature(&out, method, rawPath, pathAndQuery, headers, body, sharedSecret, clock)
	reportFields(&out, text)
	return out.String()
}

func reportSignature(out *strings.Builder, method, rawPath, pathAndQuery string, headers http.Header, body []byte,
	sharedSecret string, clock bankart.Clock) {
	var candidates []string
	for name := range headers {
		if strings.Contains(strings.ToLower(name), "signature") {
			candidates = append(candidates, name)
		}
	}
	sort.Strings(candidates)
	if len(candidates) == 0 {
		names := make([]string, 0, len(headers))
		for name := range headers {
			names = append(names, name)
		}
		sort.Strings(names)
		out.WriteString("[Q4 signature] no header naming a signature; headers were " + list(names) +
			" -> unsigned, or carried somewhere this probe does not look\n")
		return
	}
	dateHeader, date := "X-Date", firstHeader(headers, "X-Date")
	if date == "" {
		dateHeader, date = "Date", firstHeader(headers, "Date")
	}
	out.WriteString("[Q4 signature] date component from " + dateHeader + ": " + orAbsent(date) + "\n")
	if date == "" {
		out.WriteString("[Q4 signature] no Date or X-Date, so nothing can be verified\n")
		return
	}
	// A missing Content-Type is signed as the empty string, which is what the gateway would have had.
	contentType := firstHeader(headers, "Content-Type")

	uris := []string{pathAndQuery}
	if pathAndQuery != rawPath {
		uris = append(uris, rawPath)
	}
	digests := []signing.BodyDigest{signing.SHA512, signing.MD5}
	anyMatch := false
	for _, header := range candidates {
		presented := firstHeader(headers, header)
		for _, uri := range uris {
			for _, digest := range digests {
				verifier, err := bankart.NewNotificationVerifierWith(sharedSecret, digest, signatureProbeSkew, clock)
				if err != nil {
					out.WriteString("[Q4 signature] no verifier can be built: " + err.Error() + "\n")
					return
				}
				if verifier.Verify(signedRequest(method, body, contentType, date, uri), presented) == nil {
					out.WriteString("[Q4 signature] MATCH: header " + header + ", URI " + uri + ", body digest " + digest.String() + "\n")
					anyMatch = true
				}
				// not this combination otherwise; every one is tried and only matches are reported
			}
		}
	}
	if !anyMatch {
		out.WriteString("[Q4 signature] no combination of " + list(candidates) + " x {path-and-query, path} x " +
			list([]string{signing.SHA512.String(), signing.MD5.String()}) + " verified\n")
	}

	// "As delivered" means under the real window, which is what NewNotificationVerifier applies, on the recorder's
	// clock.
	strict, err := bankart.NewNotificationVerifierWith(sharedSecret, signing.SHA512, bankart.DefaultMaxSkew, clock)
	if err != nil {
		out.WriteString("[Q4 signature] the library's default verifier cannot be built: " + err.Error() + "\n")
		return
	}
	presented := firstHeader(headers, bankart.SignatureHeader)
	if err := strict.Verify(signedRequest(method, body, contentType, date, pathAndQuery), presented); err != nil {
		out.WriteString("[Q4 signature] the library's default verifier rejects it: " + err.Error() + "\n")
	} else {
		out.WriteString("[Q4 signature] the library's default verifier accepts it as delivered\n")
	}
}

// signedRequest builds the five components; the body is never nil here, which is the only thing the constructor
// refuses.
func signedRequest(method string, body []byte, contentType, date, uri string) signing.SignedRequest {
	request, _ := signing.NewSignedRequest(method, body, contentType, date, uri)
	return request
}

func reportFields(out *strings.Builder, text string) {
	parsed, err := jsonx.Parse(text)
	if err != nil {
		out.WriteString("[fields] not parseable as JSON: " + err.Error() + "\n")
		return
	}
	object, _ := parsed.(*jsonx.Object)
	for _, field := range fieldsOfInterest {
		value, present := object.Get(field)
		if !present {
			out.WriteString("[fields] " + field + ": absent\n")
			continue
		}
		out.WriteString("[fields] " + field + ": " + nodeType(value) + " " + abbreviate(render(value)) + "\n")
	}
	out.WriteString("[fields] all top-level keys: " + list(object.Keys()) + "\n")

	notification, err := bankart.ParseNotification([]byte(text))
	if err != nil {
		out.WriteString("[parser] library rejects it: " + err.Error() + "\n")
		return
	}
	code := "none"
	if notification.Code != nil {
		code = strconv.Itoa(*notification.Code)
	}
	out.WriteString("[parser] library reads it: result " + notification.Result.Wire() +
		", type " + notification.TransactionType.Wire() +
		", Message " + notification.Message +
		", Code " + code + "\n")
}

// nodeType names a parsed JSON value's type the way Jackson's JsonNodeType does.
func nodeType(value any) string {
	switch value.(type) {
	case nil:
		return "NULL"
	case string:
		return "STRING"
	case bool:
		return "BOOLEAN"
	case *jsonx.Object:
		return "OBJECT"
	case []any:
		return "ARRAY"
	}
	return "NUMBER"
}

func render(value any) string {
	text, err := jsonx.WriteValue(value)
	if err != nil {
		return fmt.Sprintf("(unrenderable: %v)", err)
	}
	return text
}

func firstHeader(headers http.Header, name string) string {
	for key, values := range headers {
		if strings.EqualFold(key, name) && len(values) > 0 {
			return values[0]
		}
	}
	return ""
}

func orAbsent(value string) string {
	if value == "" {
		return "(absent)"
	}
	return value
}

// list renders names like a Java list: [a, b].
func list(names []string) string { return "[" + strings.Join(names, ", ") + "]" }

func abbreviate(value string) string {
	runes := []rune(value)
	if len(runes) <= abbreviateAt {
		return value
	}
	return string(runes[:abbreviateAt]) + "..."
}
