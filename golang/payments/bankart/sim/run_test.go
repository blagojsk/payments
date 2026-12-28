package sim_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/sim"
)

// The commands are driven through a client aimed at an httptest gateway on loopback: nothing here reaches
// gateway.bankart.si or any other non-loopback host.

const (
	smRedirect    = `{"success":true,"uuid":"u-1","purchaseId":"p1","returnType":"REDIRECT","redirectType":"fullpage","redirectUrl":"https://pay.example/r"}`
	smDeclined    = `{"success":false,"uuid":"u-2","returnType":"ERROR","errors":[{"errorMessage":"Currency not enabled","errorCode":3002,"adapterMessage":"am","adapterCode":"ac"}]}`
	smBadSig      = `{"success":false,"errorMessage":"Invalid Date header","errorCode":1004}`
	smStatusFound = `{"success":true,"transactionStatus":"SUCCESS","uuid":"u-1","referenceUuid":"r-1","errors":[{"message":"m","code":"c"}]}`
	smRefunded    = `{"success":true,"uuid":"u-3","returnType":"FINISHED"}`
)

type smRequest struct {
	method string
	path   string
	header http.Header
	body   string
}

// smGateway is an httptest TLS gateway that records what it was asked and answers through reply.
type smGateway struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests []smRequest
}

func (g *smGateway) seen() []smRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]smRequest(nil), g.requests...)
}

// smStart starts a gateway; reply writes the answer to one request.
func smStart(t *testing.T, reply func(w http.ResponseWriter, r smRequest)) *smGateway {
	t.Helper()
	g := &smGateway{}
	g.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request := smRequest{method: r.Method, path: r.URL.Path, header: r.Header.Clone(), body: string(body)}
		g.mu.Lock()
		g.requests = append(g.requests, request)
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		reply(w, request)
	}))
	t.Cleanup(g.server.Close)
	return g
}

// smAnswer replies with the same status and body to everything.
func smAnswer(status int, body string) func(http.ResponseWriter, smRequest) {
	return func(w http.ResponseWriter, _ smRequest) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func (g *smGateway) env(t *testing.T) sim.Environment {
	return sim.Environment{
		BaseURL: g.server.URL + "/api/v3", Connector: "Example Card Sim", APIKey: "key-1234",
		Username: "sim-user", Password: smPassword, SharedSecret: smSecret,
		CallbackURL: "https://tunnel.example.test/callback?order=1", CaptureDir: t.TempDir(), ListenPort: 8099,
	}
}

// smConfigs records the configurations the run built its clients from.
type smConfigs struct {
	mu   sync.Mutex
	list []bankart.Config
}

func (c *smConfigs) all() []bankart.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]bankart.Config(nil), c.list...)
}

// options aims the run at the gateway and refuses to build a client for any other host.
func (g *smGateway) options(t *testing.T, configs *smConfigs) sim.Options {
	return sim.Options{
		Clock: smClock(),
		NewClient: func(config bankart.Config) (*bankart.Client, error) {
			if !strings.HasPrefix(config.BaseURL, g.server.URL) {
				t.Fatalf("a client was built for %s, which is not the loopback gateway %s", config.BaseURL, g.server.URL)
			}
			if configs != nil {
				configs.mu.Lock()
				configs.list = append(configs.list, config)
				configs.mu.Unlock()
			}
			return bankart.NewClientWith(config, g.server.Client(), smClock())
		},
	}
}

func smRun(t *testing.T, g *smGateway, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := sim.Run(context.Background(), args, g.env(t), &out, g.options(t, nil))
	return out.String(), err
}

func smJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("request body %q is not JSON: %v", body, err)
	}
	return decoded
}

func smField(t *testing.T, object map[string]any, path ...string) any {
	t.Helper()
	var current any = object
	for _, key := range path {
		next, ok := current.(map[string]any)
		if !ok {
			t.Fatalf("%v: %v is not an object", path, current)
		}
		current = next[key]
	}
	return current
}

func TestRunDebit(t *testing.T) {
	t.Run("the defaults: 1.00 EUR, signed, with the hosted-page and 3-D Secure fields", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRedirect))
		var configs smConfigs
		var out bytes.Buffer

		err := sim.Run(context.Background(), []string{"debit"}, g.env(t), &out, g.options(t, &configs))

		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		smContains(t, "output", out.String(),
			"debit 1.00 EUR as sim-20261027-100000\n",
			"success      true\n", "returnType   REDIRECT\n", "uuid         u-1\n", "redirectUrl  https://pay.example/r\n",
			"-> open redirectUrl, pay with a Bankart test card, then watch the listener")
		seen := g.seen()
		if len(seen) != 1 || seen[0].method != http.MethodPost || seen[0].path != "/api/v3/transaction/key-1234/debit" {
			t.Fatalf("requests = %+v, want one POST to the debit path", seen)
		}
		if seen[0].header.Get("X-Signature") == "" || seen[0].header.Get("Authorization") == "" {
			t.Errorf("the debit was not signed and authenticated: %v", seen[0].header)
		}
		if got := configs.all(); len(got) != 1 || !got[0].SignsRequests() || got[0].SharedSecret != smSecret {
			t.Errorf("configs = %+v, want one signed", got)
		}
		body := smJSON(t, seen[0].body)
		for path, want := range map[string]string{
			"merchantTransactionId":    "sim-20261027-100000",
			"amount":                   "1.00",
			"currency":                 "EUR",
			"callbackUrl":              "https://tunnel.example.test/callback?order=1",
			"successUrl":               "https://tunnel.example.test/return/success",
			"cancelUrl":                "https://tunnel.example.test/return/cancel",
			"errorUrl":                 "https://tunnel.example.test/return/error",
			"description":              "payments library sim connector run",
			"language":                 "en",
			"customer.firstName":       "Sim",
			"customer.lastName":        "Run",
			"customer.billingAddress1": "Test Street 1",
			"customer.billingCity":     "Skopje",
			"customer.billingPostcode": "1000",
			"customer.billingCountry":  "MK",
			"customer.email":           "sim-run@example.com",
		} {
			if got := smField(t, body, strings.Split(path, ".")...); got != want {
				t.Errorf("%s = %v, want %q", path, got, want)
			}
		}
	})
	t.Run("an amount and a currency", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRedirect))

		out, err := smRun(t, g, "debit", "100.00", "MKD")

		if err != nil {
			t.Fatal(err)
		}
		smContains(t, "output", out, "debit 100.00 MKD as sim-")
		body := smJSON(t, g.seen()[0].body)
		if body["amount"] != "100.00" || body["currency"] != "MKD" {
			t.Errorf("amount/currency = %v/%v", body["amount"], body["currency"])
		}
	})
	t.Run("a declined debit is an outcome that is printed", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smDeclined))

		out, err := smRun(t, g, "debit")

		if err != nil {
			t.Fatal(err)
		}
		smContains(t, "output", out, "success      false", "returnType   ERROR", "error        3002 Currency not enabled / adapter ac am")
	})
	t.Run("a refusal by the gateway is the evidence, not a failure", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusUnauthorized, smBadSig))

		out, err := smRun(t, g, "debit")

		if err != nil {
			t.Fatalf("Run returned %v, want nil: a refused request is printed", err)
		}
		smContains(t, "output", out, "refused      HTTP 401, errorCode 1004: Invalid Date header", "raw body     "+smBadSig)
		smOmits(t, "output", out, "-> open redirectUrl")
	})
	t.Run("a server error that states no verdict is not printed as a refusal", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusServiceUnavailable, "<html>down</html>"))

		out, err := smRun(t, g, "debit")

		if err != nil {
			t.Fatalf("Run returned %v, want nil", err)
		}
		smContains(t, "output", out, "no verdict   HTTP 503, outcome unknown: ", "raw body     <html>down</html>")
		smOmits(t, "output", out, "refused")
	})
	t.Run("a gateway that cannot be reached is printed as a failure", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRedirect))
		g.server.Close()

		out, err := smRun(t, g, "debit")

		if err != nil {
			t.Fatalf("Run returned %v, want nil", err)
		}
		smContains(t, "output", out, "failed       TransportError: Request to ")
	})
	t.Run("the default options are the wall clock and a real client, aimed here at loopback", func(t *testing.T) {
		plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, smRedirect)
		}))
		defer plain.Close()
		env := sim.Environment{
			BaseURL: plain.URL + "/api/v3", APIKey: "k", Username: "u", Password: "p", SharedSecret: "s",
			CallbackURL: "https://tunnel.example.test/cb",
		}
		var out bytes.Buffer

		err := sim.Run(context.Background(), []string{"debit"}, env, &out, sim.Options{})

		if err != nil {
			t.Fatal(err)
		}
		smContains(t, "output", out.String(), "debit 1.00 EUR as sim-", "returnType   REDIRECT")
	})
}

func TestRunDebitRefusals(t *testing.T) {
	cases := map[string]struct {
		args  []string
		patch func(*sim.Environment)
		parts []string
	}{
		"an amount that is not a number":          {args: []string{"debit", "ten"}, parts: []string{"amount", "not a decimal"}},
		"an amount with more than three decimals": {args: []string{"debit", "1.2345"}, parts: []string{"amount"}},
		"a blank currency":                        {args: []string{"debit", "1.00", " "}, parts: []string{"currency"}},
		"no callback URL": {args: []string{"debit"}, patch: func(e *sim.Environment) { e.CallbackURL = "" },
			parts: []string{sim.EnvCallbackURL, "is not set"}},
		"a callback URL that is not absolute": {args: []string{"debit"}, patch: func(e *sim.Environment) { e.CallbackURL = "/callback" },
			parts: []string{sim.EnvCallbackURL, "absolute URL"}},
		"a callback URL that does not parse": {args: []string{"debit"}, patch: func(e *sim.Environment) { e.CallbackURL = "https://exa mple.test" },
			parts: []string{sim.EnvCallbackURL, "absolute URL"}},
		"a configuration the library refuses": {args: []string{"debit"}, patch: func(e *sim.Environment) { e.BaseURL = "" },
			parts: []string{"baseUrl"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			g := smStart(t, smAnswer(http.StatusOK, smRedirect))
			env := g.env(t)
			if c.patch != nil {
				c.patch(&env)
			}
			var out bytes.Buffer

			err := sim.Run(context.Background(), c.args, env, &out, g.options(t, nil))

			smRefused(t, err, c.parts...)
			if len(g.seen()) != 0 || out.Len() != 0 {
				t.Errorf("a refused run reached the gateway (%+v) or printed %q", g.seen(), out.String())
			}
		})
	}
	t.Run("a client that cannot be built", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRedirect))
		broken := errors.New("no client for you")
		options := sim.Options{NewClient: func(bankart.Config) (*bankart.Client, error) { return nil, broken }}

		err := sim.Run(context.Background(), []string{"debit"}, g.env(t), io.Discard, options)

		if !errors.Is(err, broken) {
			t.Errorf("Run error = %v, want %v", err, broken)
		}
	})
}

func TestRunStatus(t *testing.T) {
	t.Run("a signed lookup, then an unsigned one", func(t *testing.T) {
		g := smStart(t, func(w http.ResponseWriter, r smRequest) {
			// The gateway's observed answer to an unsigned lookup (2026-10-28): 1004 "Invalid Date header".
			if r.header.Get("X-Signature") == "" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = io.WriteString(w, smBadSig)
				return
			}
			_, _ = io.WriteString(w, smStatusFound)
		})
		var configs smConfigs
		var out bytes.Buffer

		err := sim.Run(context.Background(), []string{"status", "sim 1/2"}, g.env(t), &out, g.options(t, &configs))

		if err != nil {
			t.Fatal(err)
		}
		want := "signed GET:\n" +
			"  success            true\n" +
			"  transactionStatus  SUCCESS\n" +
			"  uuid               u-1\n" +
			"  referenceUuid      r-1\n" +
			"  error              c m\n" +
			"unsigned GET:\n" +
			"refused      HTTP 500, errorCode 1004: Invalid Date header\n" +
			"raw body     " + smBadSig + "\n"
		if out.String() != want {
			t.Errorf("output =\n%s\nwant\n%s", out.String(), want)
		}
		seen := g.seen()
		if len(seen) != 2 {
			t.Fatalf("requests = %d, want 2", len(seen))
		}
		for i, r := range seen {
			if r.method != http.MethodGet || r.path != "/api/v3/status/key-1234/getByMerchantTransactionId/sim 1/2" {
				t.Errorf("request %d = %s %s", i, r.method, r.path)
			}
		}
		if seen[0].header.Get("X-Signature") == "" || seen[1].header.Get("X-Signature") != "" {
			t.Error("the first lookup must be signed and the second unsigned")
		}
		got := configs.all()
		if len(got) != 2 || !got[0].SignsRequests() || got[1].SignsRequests() {
			t.Errorf("configs = %+v, want signed then unsigned", got)
		}
	})
	t.Run("a transport failure on both lookups is printed twice", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smStatusFound))
		g.server.Close()

		out, err := smRun(t, g, "status", "sim-1")

		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(out, "failed       TransportError"); n != 2 {
			t.Errorf("failures printed = %d, want 2:\n%s", n, out)
		}
	})
	t.Run("a configuration the library refuses", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smStatusFound))
		env := g.env(t)
		env.BaseURL = ""

		err := sim.Run(context.Background(), []string{"status", "sim-1"}, env, io.Discard, g.options(t, nil))

		smRefused(t, err, "baseUrl")
	})
	t.Run("a client that cannot be built", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smStatusFound))
		broken := errors.New("no client for you")
		for name, failAt := range map[string]int{"signed": 1, "unsigned": 2} {
			t.Run(name, func(t *testing.T) {
				calls := 0
				options := g.options(t, nil)
				build := options.NewClient
				options.NewClient = func(config bankart.Config) (*bankart.Client, error) {
					if calls++; calls == failAt {
						return nil, broken
					}
					return build(config)
				}

				err := sim.Run(context.Background(), []string{"status", "sim-1"}, g.env(t), io.Discard, options)

				if !errors.Is(err, broken) {
					t.Errorf("Run error = %v, want %v", err, broken)
				}
			})
		}
	})
}

func TestRunRefund(t *testing.T) {
	t.Run("a refund of a debit, with the callback URL", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRefunded))
		var out bytes.Buffer

		err := sim.Run(context.Background(), []string{"refund", "debit-uuid", "1.00", "EUR"}, g.env(t), &out, g.options(t, nil))

		if err != nil {
			t.Fatal(err)
		}
		want := "refund 1.00 EUR of debit-uuid as sim-refund-20261027-100000\n" +
			"success      true\nreturnType   FINISHED\nuuid         u-3\n"
		if out.String() != want {
			t.Errorf("output =\n%s\nwant\n%s", out.String(), want)
		}
		seen := g.seen()
		if len(seen) != 1 || seen[0].method != http.MethodPost || seen[0].path != "/api/v3/transaction/key-1234/refund" {
			t.Fatalf("requests = %+v", seen)
		}
		if seen[0].header.Get("X-Signature") == "" {
			t.Error("the refund was not signed")
		}
		body := smJSON(t, seen[0].body)
		for field, want := range map[string]string{
			"merchantTransactionId": "sim-refund-20261027-100000", "referenceUuid": "debit-uuid", "amount": "1.00",
			"currency": "EUR", "callbackUrl": "https://tunnel.example.test/callback?order=1",
			"description": "payments library sim connector run",
		} {
			if body[field] != want {
				t.Errorf("%s = %v, want %q", field, body[field], want)
			}
		}
	})
	t.Run("a refund the connector disables is printed with its errors", func(t *testing.T) {
		// Refunds are disabled on the sim connector (3002, 2026-10-28).
		g := smStart(t, smAnswer(http.StatusOK, smDeclined))

		out, err := smRun(t, g, "refund", "debit-uuid", "1.00", "EUR")

		if err != nil {
			t.Fatal(err)
		}
		smContains(t, "output", out, "success      false", "returnType   ERROR", "error        3002 Currency not enabled\n")
	})
	t.Run("a refusal by the gateway", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusUnauthorized, smBadSig))

		out, err := smRun(t, g, "refund", "debit-uuid", "1.00", "EUR")

		if err != nil {
			t.Fatal(err)
		}
		smContains(t, "output", out, "refused      HTTP 401, errorCode 1004")
	})
	t.Run("refusals before the network", func(t *testing.T) {
		cases := map[string]struct {
			args  []string
			patch func(*sim.Environment)
			parts []string
		}{
			"an amount that is not a number": {args: []string{"refund", "u", "ten", "EUR"}, parts: []string{"amount"}},
			"a blank currency":               {args: []string{"refund", "u", "1.00", " "}, parts: []string{"currency"}},
			"a blank debit uuid":             {args: []string{"refund", " ", "1.00", "EUR"}, parts: []string{"referenceUuid"}},
			"no callback URL": {args: []string{"refund", "u", "1.00", "EUR"}, patch: func(e *sim.Environment) { e.CallbackURL = "" },
				parts: []string{sim.EnvCallbackURL}},
			"a configuration the library refuses": {args: []string{"refund", "u", "1.00", "EUR"}, patch: func(e *sim.Environment) { e.BaseURL = "" },
				parts: []string{"baseUrl"}},
		}
		for name, c := range cases {
			t.Run(name, func(t *testing.T) {
				g := smStart(t, smAnswer(http.StatusOK, smRefunded))
				env := g.env(t)
				if c.patch != nil {
					c.patch(&env)
				}
				var out bytes.Buffer

				err := sim.Run(context.Background(), c.args, env, &out, g.options(t, nil))

				smRefused(t, err, c.parts...)
				if len(g.seen()) != 0 || out.Len() != 0 {
					t.Errorf("a refused run reached the gateway (%+v) or printed %q", g.seen(), out.String())
				}
			})
		}
	})
	t.Run("a client that cannot be built", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRefunded))
		broken := errors.New("no client for you")
		options := sim.Options{NewClient: func(bankart.Config) (*bankart.Client, error) { return nil, broken }}

		err := sim.Run(context.Background(), []string{"refund", "u", "1.00", "EUR"}, g.env(t), io.Discard, options)

		if !errors.Is(err, broken) {
			t.Errorf("Run error = %v, want %v", err, broken)
		}
	})
}

func TestRunCheckMakesNoRequest(t *testing.T) {
	g := smStart(t, smAnswer(http.StatusOK, smRedirect))
	env := g.env(t)

	var buffer bytes.Buffer
	err := sim.Run(context.Background(), []string{"check"}, env, &buffer, g.options(t, nil))
	out := buffer.String()

	if err != nil {
		t.Fatal(err)
	}
	if want := env.Describe() + "\n"; out != want {
		t.Errorf("output =\n%s\nwant\n%s", out, want)
	}
	smOmits(t, "output", out, smPassword, smSharedSecret, "key-1234")
	if len(g.seen()) != 0 {
		t.Errorf("check made requests: %+v", g.seen())
	}
}

func TestRunUsage(t *testing.T) {
	g := smStart(t, smAnswer(http.StatusOK, smRedirect))
	text := []string{
		"Manual Bankart sim connector run. Bankart sim connector credentials only; never in CI.",
		sim.EnvConnector + ` (must end in "Sim")`, sim.EnvAPIKey, sim.EnvUsername, sim.EnvPassword, sim.EnvSharedSecret,
		"optional " + sim.EnvBaseURL + " (default " + sim.DefaultBaseURL + ")", sim.EnvCallbackURL, sim.EnvCaptureDir, sim.EnvListenPort,
		"check ", "listen ", "debit [amount] [currency]", "status <merchantTransactionId>", "refund <debitUuid> <amount> <currency>",
		"docs/sim-connector.md",
	}

	t.Run("no arguments print the usage and are not an error", func(t *testing.T) {
		out, err := smRun(t, g)

		if err != nil {
			t.Fatal(err)
		}
		smContains(t, "usage", out, text...)
	})
	for name, args := range map[string][]string{
		"an unknown command":          {"charge"},
		"status without an id":        {"status"},
		"status with two ids":         {"status", "a", "b"},
		"refund with too few":         {"refund", "u", "1.00"},
		"refund with too many":        {"refund", "u", "1.00", "EUR", "extra"},
		"an empty command":            {""},
		"a command in the wrong case": {"Check"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := smRun(t, g, args...)

			if !errors.Is(err, sim.ErrUsage) {
				t.Errorf("Run error = %v, want ErrUsage", err)
			}
			smContains(t, "usage", out, text...)
		})
	}
	if len(g.seen()) != 0 {
		t.Errorf("usage made requests: %+v", g.seen())
	}
}

func TestRunListen(t *testing.T) {
	t.Run("listens on loopback at the configured port and records until the context is done", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRedirect))
		env := g.env(t)
		var asked string
		var ln net.Listener
		options := g.options(t, nil)
		options.Listen = func(address string) (net.Listener, error) {
			asked = address
			var err error
			ln, err = net.Listen("tcp", "127.0.0.1:0")
			return ln, err
		}
		out := &smBuffer{}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- sim.Run(ctx, []string{"listen"}, env, out, options) }()
		smWaitFor(t, out, "Listening on ")

		response, err := http.Post("http://"+ln.Addr().String()+"/callback?order=1", "application/json", strings.NewReader(smErrorBody))
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		cancel()

		if asked != "127.0.0.1:8099" {
			t.Errorf("listened on %q, want 127.0.0.1:8099", asked)
		}
		if string(answer) != bankart.NotificationAcknowledgement {
			t.Errorf("answered %q", answer)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("listen did not return after the context was done")
		}
		smContains(t, "output", out.String(), "captures go to ", "=== POST /callback?order=1 at ")
		if len(g.seen()) != 0 {
			t.Errorf("listen made requests: %+v", g.seen())
		}
	})
	t.Run("a port that cannot be opened", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRedirect))
		options := sim.Options{Listen: func(string) (net.Listener, error) { return nil, errors.New("address in use") }}

		err := sim.Run(context.Background(), []string{"listen"}, g.env(t), io.Discard, options)

		if err == nil || !strings.Contains(err.Error(), "listen on port 8099: address in use") {
			t.Errorf("Run error = %v", err)
		}
	})
	t.Run("the default listener is a real one on loopback", func(t *testing.T) {
		probe, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := probe.Addr().(*net.TCPAddr).Port
		_ = probe.Close()
		env := sim.Environment{SharedSecret: smSecret, CaptureDir: t.TempDir(), ListenPort: port}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		out := &smBuffer{}

		if err := sim.Run(ctx, []string{"listen"}, env, out, sim.Options{}); err != nil {
			t.Fatal(err)
		}
		smContains(t, "output", out.String(), fmt.Sprintf("Listening on 127.0.0.1:%d;", port))
	})
}

func TestMainCommand(t *testing.T) {
	complete := func(t *testing.T) map[string]string {
		values := smComplete(t)
		values[sim.EnvCallbackURL] = "https://tunnel.example.test/callback"
		return values
	}
	runMain := func(t *testing.T, values map[string]string, options sim.Options, args ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := sim.Main(context.Background(), args, smLookup(values), &stdout, &stderr, options)
		return code, stdout.String(), stderr.String()
	}

	t.Run("no arguments print the usage without reading the environment", func(t *testing.T) {
		code, stdout, stderr := runMain(t, map[string]string{}, sim.Options{})

		if code != 0 || stderr != "" {
			t.Errorf("code %d, stderr %q", code, stderr)
		}
		smContains(t, "stdout", stdout, "Manual Bankart sim connector run")
	})
	t.Run("check prints the masked configuration", func(t *testing.T) {
		code, stdout, stderr := runMain(t, complete(t), sim.Options{}, "check")

		if code != 0 || stderr != "" {
			t.Errorf("code %d, stderr %q", code, stderr)
		}
		smContains(t, "stdout", stdout, "****1234", "connector     Example Card Sim")
		smOmits(t, "stdout", stdout, smPassword, smSharedSecret, smAPIKey)
	})
	t.Run("a usage error exits 2", func(t *testing.T) {
		code, stdout, _ := runMain(t, complete(t), sim.Options{}, "charge")

		if code != 2 {
			t.Errorf("code = %d, want 2", code)
		}
		smContains(t, "stdout", stdout, "Manual Bankart sim connector run")
	})
	t.Run("a refused argument exits 1 and says so", func(t *testing.T) {
		values := complete(t)
		delete(values, sim.EnvCallbackURL)

		code, stdout, stderr := runMain(t, values, sim.Options{}, "debit")

		if code != 1 || stdout != "" {
			t.Errorf("code %d, stdout %q", code, stdout)
		}
		smContains(t, "stderr", stderr, "Refused: ", sim.EnvCallbackURL)
	})
	t.Run("any other failure exits 1", func(t *testing.T) {
		options := sim.Options{Listen: func(string) (net.Listener, error) { return nil, errors.New("address in use") }}

		code, _, stderr := runMain(t, complete(t), options, "listen")

		if code != 1 {
			t.Errorf("code = %d, want 1", code)
		}
		smContains(t, "stderr", stderr, "Error: listen on port 8099: address in use")
		if strings.Contains(stderr, "Refused") {
			t.Errorf("stderr %q should not call a listener failure a refusal", stderr)
		}
	})
	t.Run("a debit through the gateway", func(t *testing.T) {
		g := smStart(t, smAnswer(http.StatusOK, smRedirect))
		values := complete(t)
		values[sim.EnvBaseURL] = g.server.URL + "/api/v3"

		code, stdout, stderr := runMain(t, values, g.options(t, nil), "debit", "5.00", "EUR")

		if code != 0 || stderr != "" {
			t.Errorf("code %d, stderr %q", code, stderr)
		}
		smContains(t, "stdout", stdout, "debit 5.00 EUR as sim-20261027-100000", "returnType   REDIRECT")
	})
}

// The refusals Main reports as such are exactly the ones matching ErrInvalidArgument.
func TestRunRefusalsMatchInvalidArgument(t *testing.T) {
	env := sim.Environment{}

	_, err := env.RequireCallbackURL()

	var invalid *payments.InvalidArgumentError
	if !errors.As(err, &invalid) || invalid.Field != sim.EnvCallbackURL {
		t.Errorf("error %v is not an InvalidArgumentError naming %s", err, sim.EnvCallbackURL)
	}
}
