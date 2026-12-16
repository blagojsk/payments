package sim_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/signing"
	"github.com/blagojsk/payments/golang/payments/bankart/sim"
)

// The recorder's report is what a sim connector run's findings are read from, so its readings are pinned against
// requests built here, with signatures computed by the signing package rather than by the recorder.

const (
	smSecret      = "sim-secret"
	smContentType = "application/json; charset=utf-8"
	smErrorBody   = `{"result":"ERROR","uuid":"u1","transactionType":"DEBIT","errorMessage":"STOLEN_CARD","errorCode":2016}`
)

var smNow = time.Date(2026, 10, 27, 10, 0, 0, 0, time.UTC)

func smClock() bankart.Clock { return bankart.FixedClock(smNow) }

// smHeaders builds request headers from name/value pairs, canonicalising the names as a server would.
func smHeaders(pairs ...string) http.Header {
	headers := http.Header{}
	for i := 0; i < len(pairs); i += 2 {
		headers.Add(pairs[i], pairs[i+1])
	}
	return headers
}

func smSign(t *testing.T, secret string, digest signing.BodyDigest, method, body, contentType, date, uri string) string {
	t.Helper()
	signer, err := signing.NewSignerWithDigest(secret, digest)
	if err != nil {
		t.Fatal(err)
	}
	return signer.Sign(method, []byte(body), contentType, date, uri)
}

func smAnalyse(method, path, query string, headers http.Header, body string) string {
	return sim.Analyse(method, path, query, headers, []byte(body), smSecret, smClock())
}

func TestAnalyseReportsWhichURIFormWasSigned(t *testing.T) {
	date := signing.FormatDate(smNow)
	signature := smSign(t, smSecret, signing.SHA512, "POST", smErrorBody, smContentType, date, "/cb?order=1")

	report := smAnalyse("POST", "/cb", "order=1",
		smHeaders("Content-Type", smContentType, "Date", date, "X-Signature", signature, "Authorization", "Basic c2VjcmV0"),
		smErrorBody)

	smContains(t, "report", report,
		"=== POST /cb?order=1 at 2026-10-27T10:00:00Z ===",
		"[Q1 JSON or XML]", "-> JSON",
		"[Q4 signature] date component from Date: "+date,
		"MATCH: header X-Signature, URI /cb?order=1, body digest SHA512",
		"the library's default verifier accepts it",
		`[fields] errorMessage: STRING "STOLEN_CARD"`,
		"[fields] errorCode: NUMBER 2016",
		"[fields] message: absent",
		"[fields] referenceUuid: absent",
		"Message STOLEN_CARD",
		"Code 2016",
		"result ERROR, type DEBIT",
		"Authorization: (redacted)")
	smOmits(t, "report", report, "URI /cb, body digest", "c2VjcmV0", "no combination")
}

func TestAnalyseReportsAnUnsignedCallback(t *testing.T) {
	report := smAnalyse("POST", "/cb", "", smHeaders("Content-Type", smContentType), `{"result":"OK"}`)

	smContains(t, "report", report, "[Q4 signature] no header naming a signature", "headers were [Content-Type]")
}

func TestAnalyseReportsAnXMLBody(t *testing.T) {
	report := smAnalyse("POST", "/cb", "", smHeaders("Content-Type", "text/xml"), "<callback/>")

	smContains(t, "report", report, "-> XML", "not parseable as JSON")
}

func TestAnalyseReportsABrowserReturnWithNoBodyAsSuch(t *testing.T) {
	report := smAnalyse("GET", "/cb/return/success", "", http.Header{}, "")

	smContains(t, "report", report, "[body] empty", "=== GET /cb/return/success at ")
	smOmits(t, "report", report, "[Q1", "[Q4", "[fields]")
}

func TestAnalyseTheSignatureProbe(t *testing.T) {
	date := signing.FormatDate(smNow)
	sign := func(t *testing.T, digest signing.BodyDigest, uri string) string {
		return smSign(t, smSecret, digest, "POST", smErrorBody, smContentType, date, uri)
	}

	t.Run("a callback signed over the path alone is reported as such and is not the library's default", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "order=1",
			smHeaders("Content-Type", smContentType, "Date", date, "X-Signature", sign(t, signing.SHA512, "/cb")), smErrorBody)

		smContains(t, "report", report, "MATCH: header X-Signature, URI /cb, body digest SHA512",
			"the library's default verifier rejects it: Notification signature did not match")
		smOmits(t, "report", report, "URI /cb?order=1, body digest")
	})
	t.Run("an MD5 digest is found", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "",
			smHeaders("Content-Type", smContentType, "Date", date, "X-Signature", sign(t, signing.MD5, "/cb")), smErrorBody)

		smContains(t, "report", report, "MATCH: header X-Signature, URI /cb, body digest MD5",
			"the library's default verifier rejects it")
		smOmits(t, "report", report, "body digest SHA512")
	})
	t.Run("X-Date is preferred to Date", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "",
			smHeaders("Content-Type", smContentType, "Date", "Mon, 01 Jan 2001 00:00:00 GMT", "X-Date", date,
				"X-Signature", sign(t, signing.SHA512, "/cb")), smErrorBody)

		smContains(t, "report", report, "date component from X-Date: "+date, "MATCH: header X-Signature, URI /cb")
	})
	t.Run("a missing Content-Type is signed as the empty string", func(t *testing.T) {
		signature := smSign(t, smSecret, signing.SHA512, "POST", smErrorBody, "", date, "/cb")

		report := smAnalyse("POST", "/cb", "", smHeaders("Date", date, "X-Signature", signature), smErrorBody)

		smContains(t, "report", report, "Content-Type (absent)", "MATCH: header X-Signature, URI /cb")
	})
	t.Run("every header naming a signature is tried", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "",
			smHeaders("Content-Type", smContentType, "Date", date, "X-Signature", "garbage",
				"X-Body-Signature", sign(t, signing.SHA512, "/cb")), smErrorBody)

		smContains(t, "report", report, "MATCH: header X-Body-Signature, URI /cb")
		smOmits(t, "report", report, "MATCH: header X-Signature,")
	})
	t.Run("a wrong secret matches nothing", func(t *testing.T) {
		signature := smSign(t, "another-secret", signing.SHA512, "POST", smErrorBody, smContentType, date, "/cb")

		report := smAnalyse("POST", "/cb", "",
			smHeaders("Content-Type", smContentType, "Date", date, "X-Signature", signature), smErrorBody)

		smContains(t, "report", report,
			"no combination of [X-Signature] x {path-and-query, path} x [SHA512, MD5] verified",
			"the library's default verifier rejects it")
		smOmits(t, "report", report, "MATCH")
	})
	t.Run("a date outside the default window is a separate finding from the signature", func(t *testing.T) {
		old := signing.FormatDate(smNow.Add(-2 * time.Hour))
		signature := smSign(t, smSecret, signing.SHA512, "POST", smErrorBody, smContentType, old, "/cb")

		report := smAnalyse("POST", "/cb", "",
			smHeaders("Content-Type", smContentType, "Date", old, "X-Signature", signature), smErrorBody)

		smContains(t, "report", report, "MATCH: header X-Signature, URI /cb, body digest SHA512",
			"the library's default verifier rejects it: Notification Date "+old+" is 7200s away from now")
	})
	t.Run("no date means nothing can be verified", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "",
			smHeaders("Content-Type", smContentType, "X-Signature", "whatever"), smErrorBody)

		smContains(t, "report", report, "date component from Date: (absent)", "no Date or X-Date, so nothing can be verified")
		smOmits(t, "report", report, "MATCH", "no combination")
	})
	t.Run("an empty shared secret cannot verify anything and says so", func(t *testing.T) {
		report := sim.Analyse("POST", "/cb", "", smHeaders("Date", date, "X-Signature", "whatever"),
			[]byte(smErrorBody), "", smClock())

		smContains(t, "report", report, "no verifier can be built: sharedSecret must not be empty")
	})
	t.Run("a nil body is an empty one", func(t *testing.T) {
		report := sim.Analyse("GET", "/cb", "", nil, nil, smSecret, smClock())

		smContains(t, "report", report, "[body] empty")
	})
}

func TestAnalyseTheBodyReadings(t *testing.T) {
	t.Run("every JSON type is named as Jackson names it", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "", http.Header{},
			`{"message":null,"code":"2016","errorMessage":true,"returnData":{"a":1},"amount":"1.00","transactionType":["x"],"extra":1.5}`)

		smContains(t, "report", report,
			"[fields] message: NULL null",
			`[fields] code: STRING "2016"`,
			"[fields] errorMessage: BOOLEAN true",
			`[fields] returnData: OBJECT {"a":1}`,
			`[fields] amount: STRING "1.00"`,
			`[fields] transactionType: ARRAY ["x"]`,
			"[fields] errorCode: absent",
			"[fields] all top-level keys: [message, code, errorMessage, returnData, amount, transactionType, extra]",
			"[parser] library rejects it: Could not parse notification body")
	})
	t.Run("a long value is abbreviated", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "", http.Header{}, `{"errorMessage":"`+strings.Repeat("x", 300)+`"}`)

		smContains(t, "report", report, strings.Repeat("x", 190)+"...")
		fields := report[strings.Index(report, "[fields] errorMessage"):strings.Index(report, "[fields] errorCode")]
		smOmits(t, "errorMessage line", fields, strings.Repeat("x", 250))
	})
	t.Run("a top level that is not an object has no fields", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "", http.Header{}, `[1,2]`)

		smContains(t, "report", report, "-> neither", "[fields] message: absent", "[fields] all top-level keys: []",
			"[parser] library rejects it")
	})
	t.Run("malformed JSON is reported with its offset", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "", http.Header{}, `{"a":`)

		smContains(t, "report", report, "-> JSON", "[fields] not parseable as JSON: ", "offset")
	})
	t.Run("a non-ASCII first character is shown whole", func(t *testing.T) {
		report := smAnalyse("POST", "/cb", "", http.Header{}, "é{}")

		smContains(t, "report", report, "body starts with 'é' -> neither", "not parseable as JSON")
	})
	t.Run("surrounding whitespace is ignored and multi-valued headers are joined, in name order", func(t *testing.T) {
		headers := http.Header{"X-Zeta": {"1"}, "Accept": {"a", "b"}}

		report := smAnalyse("POST", "/cb", "", headers, "\n  {}  \n")

		smContains(t, "report", report, "header Accept: a, b\nheader X-Zeta: 1\n", "-> JSON", "Content-Type (absent)")
	})
}

// smBuffer is a bytes.Buffer safe for the recorder's goroutines and the test's.
type smBuffer struct {
	mu   sync.Mutex
	text strings.Builder
}

func (b *smBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

func (b *smBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// smWaitFor polls until the buffer contains part, or fails the test.
func smWaitFor(t *testing.T, buffer *smBuffer, part string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(buffer.String(), part) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %q in:\n%s", part, buffer.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func smRecorder(t *testing.T) (*sim.CallbackRecorder, *smBuffer, sim.Environment) {
	t.Helper()
	env := sim.Environment{SharedSecret: smSecret, CaptureDir: t.TempDir(), ListenPort: sim.DefaultListenPort}
	out := &smBuffer{}
	return sim.NewCallbackRecorder(env, smClock(), out), out, env
}

func smCaptures(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestRecorderAnswersOKAndCapturesWhatItReceived(t *testing.T) {
	recorder, out, env := smRecorder(t)
	gateway := httptest.NewServer(recorder.Handler())
	defer gateway.Close()
	date := signing.FormatDate(smNow)
	signature := smSign(t, smSecret, signing.SHA512, "POST", smErrorBody, smContentType, date, "/cb?order=1")

	post := func(body, query string) *http.Response {
		request, _ := http.NewRequest(http.MethodPost, gateway.URL+"/cb?"+query, strings.NewReader(body))
		request.Header.Set("Content-Type", smContentType)
		request.Header.Set("Date", date)
		request.Header.Set("X-Signature", signature)
		request.Header.Set("Authorization", "Basic c2VjcmV0")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	verified := post(smErrorBody, "order=1")
	unverified := post(`{"result":"OK"}`, "order=2")
	browser, err := http.Get(gateway.URL + "/cb/return/success")
	if err != nil {
		t.Fatal(err)
	}

	for name, response := range map[string]*http.Response{"verified": verified, "unverified": unverified, "browser return": browser} {
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK || string(body) != bankart.NotificationAcknowledgement {
			t.Errorf("%s answered %d %q, want 200 %q", name, response.StatusCode, body, bankart.NotificationAcknowledgement)
		}
	}
	files := smCaptures(t, env.CaptureDir)
	if len(files) != 3 {
		t.Fatalf("captures = %v, want 3", files)
	}
	var combined strings.Builder
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		combined.Write(data)
		if !strings.Contains(string(data), "\n--- raw body ---\n") {
			t.Errorf("capture %s has no raw body section", file)
		}
		if !strings.HasPrefix(filepath.Base(file), "20261027-100000-000-") {
			t.Errorf("capture name %s is not stamped from the clock", filepath.Base(file))
		}
	}
	smContains(t, "captures", combined.String(), "MATCH: header X-Signature, URI /cb?order=1, body digest SHA512",
		smErrorBody, "[body] empty", "Authorization: (redacted)")
	smOmits(t, "captures", combined.String(), "c2VjcmV0")
	smContains(t, "output", out.String(), "(captured to ", "=== POST /cb?order=1 at ", "=== GET /cb/return/success at ")
	if names := map[string]bool{filepath.Base(files[0]): true, filepath.Base(files[1]): true, filepath.Base(files[2]): true}; len(names) != 3 {
		t.Errorf("capture names collide: %v", files)
	}
}

func TestRecorderStillAnswersWhenItCannotCapture(t *testing.T) {
	_, out, env := smRecorder(t)
	env.CaptureDir = filepath.Join(t.TempDir(), "missing", "dir")
	recorder := sim.NewCallbackRecorder(env, smClock(), out)
	request := httptest.NewRequest(http.MethodPost, "/cb", strings.NewReader(`{"result":"OK"}`))
	response := httptest.NewRecorder()

	recorder.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK || response.Body.String() != bankart.NotificationAcknowledgement {
		t.Errorf("answered %d %q, want 200 OK", response.Code, response.Body.String())
	}
	smContains(t, "output", out.String(), "(capture failed: ", "=== POST /cb at ")
}

type smFailingBody struct{}

func (smFailingBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

func TestRecorderRefusesABodyItCannotRead(t *testing.T) {
	recorder, out, env := smRecorder(t)

	t.Run("unreadable", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/cb", smFailingBody{})
		response := httptest.NewRecorder()

		recorder.Handler().ServeHTTP(response, request)

		if response.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", response.Code)
		}
		smContains(t, "output", out.String(), "(request body not read: connection reset)")
	})
	t.Run("too large", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/cb", strings.NewReader(strings.Repeat("x", 1<<20+1)))
		response := httptest.NewRecorder()

		recorder.Handler().ServeHTTP(response, request)

		if response.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want 413", response.Code)
		}
	})
	if files := smCaptures(t, env.CaptureDir); len(files) != 0 {
		t.Errorf("captured %v, want nothing", files)
	}
}

func TestRecorderServesUntilTheContextIsDone(t *testing.T) {
	recorder, out, env := smRecorder(t)
	env.CaptureDir = filepath.Join(env.CaptureDir, "nested", "captures")
	recorder = sim.NewCallbackRecorder(env, smClock(), out)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- recorder.Serve(ctx, ln) }()
	smWaitFor(t, out, "Listening on "+ln.Addr().String())

	response, err := http.Post("http://"+ln.Addr().String()+"/cb", "application/json", strings.NewReader(`{"result":"OK"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	cancel()

	select {
	case err := <-served:
		if err != nil {
			t.Errorf("Serve returned %v, want nil after the context is done", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return after the context was done")
	}
	if files := smCaptures(t, env.CaptureDir); len(files) != 1 {
		t.Errorf("captures = %v, want 1 in the created directory", files)
	}
	if _, err := net.Dial("tcp", ln.Addr().String()); err == nil {
		t.Error("the listener is still accepting after Serve returned")
	}
}

func TestRecorderServeFailures(t *testing.T) {
	t.Run("a capture directory that cannot be created", func(t *testing.T) {
		_, out, env := smRecorder(t)
		file := filepath.Join(env.CaptureDir, "a-file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		env.CaptureDir = file
		recorder := sim.NewCallbackRecorder(env, smClock(), out)
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}

		err = recorder.Serve(context.Background(), ln)

		if err == nil || !strings.Contains(err.Error(), "create the capture directory") {
			t.Errorf("Serve error = %v", err)
		}
		if _, dialErr := net.Dial("tcp", ln.Addr().String()); dialErr == nil {
			t.Error("the listener was left open")
		}
	})
	t.Run("a listener that is already closed", func(t *testing.T) {
		recorder, _, _ := smRecorder(t)
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_ = ln.Close()

		if err := recorder.Serve(context.Background(), ln); err == nil {
			t.Error("Serve returned nil for a closed listener")
		}
	})
}
