package sim_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
	"github.com/blagojsk/payments/golang/payments/bankart/sim"
)

// The guards are the terms of the repository's exception to "never call a live gateway", so each one is pinned.
// Nothing here touches the network.

const (
	smAPIKey       = "sim-api-key-1234"
	smPassword     = "sim-password"
	smSharedSecret = "sim-secret"
)

// smComplete is a complete, valid environment whose capture directory is outside any repository.
func smComplete(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		sim.EnvConnector:    "Example Card Sim",
		sim.EnvAPIKey:       smAPIKey,
		sim.EnvUsername:     "sim-user",
		sim.EnvPassword:     smPassword,
		sim.EnvSharedSecret: smSharedSecret,
		sim.EnvCaptureDir:   t.TempDir(),
	}
}

func smLookup(env map[string]string) func(string) string {
	return func(name string) string { return env[name] }
}

func smLoad(t *testing.T, env map[string]string) sim.Environment {
	t.Helper()
	loaded, err := sim.LoadEnvironment(smLookup(env))
	if err != nil {
		t.Fatalf("LoadEnvironment: %v", err)
	}
	return loaded
}

// smRefused fails unless err is a refusal (matching payments.ErrInvalidArgument) whose message contains every part.
func smRefused(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want a refusal containing %q", parts)
	}
	if !errors.Is(err, payments.ErrInvalidArgument) {
		t.Errorf("error %v does not match payments.ErrInvalidArgument", err)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err, part)
		}
	}
}

func smContains(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%s does not contain %q:\n%s", what, part, text)
		}
	}
}

func smOmits(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) {
			t.Errorf("%s contains %q:\n%s", what, part, text)
		}
	}
}

func TestEnvironmentReadsACompleteEnvironment(t *testing.T) {
	env := smLoad(t, smComplete(t))

	if env.BaseURL != sim.DefaultBaseURL {
		t.Errorf("BaseURL = %q, want the default %q", env.BaseURL, sim.DefaultBaseURL)
	}
	if env.ListenPort != sim.DefaultListenPort {
		t.Errorf("ListenPort = %d, want %d", env.ListenPort, sim.DefaultListenPort)
	}
	if env.Connector != "Example Card Sim" || env.APIKey != smAPIKey || env.Username != "sim-user" ||
		env.Password != smPassword || env.SharedSecret != smSharedSecret || env.CallbackURL != "" {
		t.Errorf("fields = %+v", struct{ Connector, Username, CallbackURL string }{env.Connector, env.Username, env.CallbackURL})
	}

	signed, err := env.SignedConfig()
	if err != nil || !signed.SignsRequests() {
		t.Errorf("SignedConfig signs = %v, err %v, want true", signed.SignsRequests(), err)
	}
	unsigned, err := env.UnsignedConfig()
	if err != nil || unsigned.SignsRequests() {
		t.Errorf("UnsignedConfig signs = %v, err %v, want false", unsigned.SignsRequests(), err)
	}
}

func TestEnvironmentRefusesANonSimConnector(t *testing.T) {
	t.Run("a connector whose name does not end in Sim is refused", func(t *testing.T) {
		values := smComplete(t)
		values[sim.EnvConnector] = "Example Card"

		_, err := sim.LoadEnvironment(smLookup(values))

		smRefused(t, err, `does not end in "Sim"`, sim.EnvConnector)
	})
	t.Run("the production base URL does not rescue a non-Sim name", func(t *testing.T) {
		for name, baseURL := range map[string]string{"default": "", "explicit": bankart.ProductionBaseURL} {
			t.Run(name, func(t *testing.T) {
				values := smComplete(t)
				values[sim.EnvConnector] = "Example Card"
				values[sim.EnvBaseURL] = baseURL

				_, err := sim.LoadEnvironment(smLookup(values))

				smRefused(t, err, `does not end in "Sim"`, "gateway.bankart.si")
			})
		}
	})
	t.Run("Sim is matched without regard to case", func(t *testing.T) {
		for _, name := range []string{"Example Card SIM", "example-sim", "Sim"} {
			values := smComplete(t)
			values[sim.EnvConnector] = name
			if got := smLoad(t, values).Connector; got != name {
				t.Errorf("Connector = %q, want %q", got, name)
			}
		}
	})
	t.Run("a name that merely contains Sim is refused", func(t *testing.T) {
		values := smComplete(t)
		values[sim.EnvConnector] = "Simulated Card"

		_, err := sim.LoadEnvironment(smLookup(values))

		smRefused(t, err, `does not end in "Sim"`)
	})
}

func TestEnvironmentRefusesToRunInCI(t *testing.T) {
	values := smComplete(t)
	values["CI"] = "true"

	_, err := sim.LoadEnvironment(smLookup(values))

	smRefused(t, err, "never runs in CI")
}

func TestEnvironmentBlankCIIsNotCI(t *testing.T) {
	values := smComplete(t)
	values["CI"] = "  "

	smLoad(t, values)
}

func TestEnvironmentRefusesAMissingCredential(t *testing.T) {
	for _, name := range []string{sim.EnvConnector, sim.EnvAPIKey, sim.EnvUsername, sim.EnvPassword, sim.EnvSharedSecret} {
		t.Run(name, func(t *testing.T) {
			values := smComplete(t)
			delete(values, name)

			_, err := sim.LoadEnvironment(smLookup(values))

			smRefused(t, err, name, "is not set")
		})
		t.Run(name+" blank", func(t *testing.T) {
			values := smComplete(t)
			values[name] = " \t "

			_, err := sim.LoadEnvironment(smLookup(values))

			smRefused(t, err, name, "is not set")
		})
	}
}

func TestEnvironmentRefusesAPlainHTTPBaseURL(t *testing.T) {
	t.Run("http", func(t *testing.T) {
		values := smComplete(t)
		values[sim.EnvBaseURL] = "http://gateway.bankart.si/api/v3"

		_, err := sim.LoadEnvironment(smLookup(values))

		smRefused(t, err, sim.EnvBaseURL, "must be https")
	})
	t.Run("no host", func(t *testing.T) {
		values := smComplete(t)
		values[sim.EnvBaseURL] = "https:///api/v3"

		_, err := sim.LoadEnvironment(smLookup(values))

		smRefused(t, err, sim.EnvBaseURL, "no host")
	})
	t.Run("unparseable", func(t *testing.T) {
		values := smComplete(t)
		values[sim.EnvBaseURL] = "https://exa mple.test/api"

		_, err := sim.LoadEnvironment(smLookup(values))

		smRefused(t, err, sim.EnvBaseURL, "not a valid URL")
	})
	t.Run("a base URL override is trimmed and used", func(t *testing.T) {
		values := smComplete(t)
		values[sim.EnvBaseURL] = "  HTTPS://sim.example.test/api/v3  "

		if got := smLoad(t, values).BaseURL; got != "HTTPS://sim.example.test/api/v3" {
			t.Errorf("BaseURL = %q", got)
		}
	})
}

func TestEnvironmentRefusesACaptureDirInsideAGitWorkTree(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"a directory below the work tree": filepath.Join(repo, "captures"),
		"the work tree itself":            repo,
		"a nested directory":              filepath.Join(repo, "a", "b", "c"),
	} {
		t.Run(name, func(t *testing.T) {
			values := smComplete(t)
			values[sim.EnvCaptureDir] = dir

			_, err := sim.LoadEnvironment(smLookup(values))

			smRefused(t, err, "git working tree", sim.EnvCaptureDir)
		})
	}
	if !sim.InsideGitWorkTree(filepath.Join(repo, "captures")) || sim.InsideGitWorkTree(t.TempDir()) {
		t.Error("InsideGitWorkTree disagrees with the refusal")
	}
}

func TestEnvironmentDefaultCaptureDirIsUnderTheTempDirectory(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	values := smComplete(t)
	delete(values, sim.EnvCaptureDir)

	env := smLoad(t, values)

	if want := filepath.Join(tmp, "bankart-sim-captures"); env.CaptureDir != want {
		t.Errorf("CaptureDir = %q, want %q", env.CaptureDir, want)
	}
}

func TestEnvironmentListenPort(t *testing.T) {
	t.Run("an override", func(t *testing.T) {
		values := smComplete(t)
		values[sim.EnvListenPort] = " 9123 "

		if got := smLoad(t, values).ListenPort; got != 9123 {
			t.Errorf("ListenPort = %d, want 9123", got)
		}
	})
	for _, bad := range []string{"abc", "0", "-1", "65536", "80.5"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			values := smComplete(t)
			values[sim.EnvListenPort] = bad

			_, err := sim.LoadEnvironment(smLookup(values))

			smRefused(t, err, sim.EnvListenPort, "1 to 65535")
		})
	}
}

func TestEnvironmentCallbackURL(t *testing.T) {
	t.Run("debit and refund need a callback URL", func(t *testing.T) {
		env := smLoad(t, smComplete(t))

		_, err := env.RequireCallbackURL()

		smRefused(t, err, sim.EnvCallbackURL)
	})
	t.Run("a callback URL is trimmed and returned", func(t *testing.T) {
		values := smComplete(t)
		values[sim.EnvCallbackURL] = " https://tunnel.example.test/callback?order=1 "
		env := smLoad(t, values)

		got, err := env.RequireCallbackURL()

		if err != nil || got != "https://tunnel.example.test/callback?order=1" {
			t.Errorf("RequireCallbackURL = %q, %v", got, err)
		}
	})
}

func TestEnvironmentNeverPrintsSecrets(t *testing.T) {
	values := smComplete(t)
	values[sim.EnvCallbackURL] = "https://tunnel.example.test/callback"
	env := smLoad(t, values)

	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("loaded", "env", env)
	forms := map[string]string{
		"Describe": env.Describe(),
		"String":   env.String(),
		"%v":       fmt.Sprintf("%v", env),
		"%+v":      fmt.Sprintf("%+v", env),
		"%#v":      fmt.Sprintf("%#v", env),
		"%s":       env.String(),
		"pointer":  fmt.Sprintf("%v", &env),
		"slog":     logged.String(),
	}
	for form, text := range forms {
		t.Run(form, func(t *testing.T) {
			smOmits(t, form, text, smPassword, smSharedSecret, smAPIKey)
			smContains(t, form, text, "****1234", "Example Card Sim", "sim-user")
		})
	}
	smContains(t, "Describe", env.Describe(),
		"base URL      "+sim.DefaultBaseURL, "callback URL  https://tunnel.example.test/callback", "listen port   8099")
}

func TestEnvironmentDescribesWhatIsNotSet(t *testing.T) {
	env := smLoad(t, smComplete(t))

	smContains(t, "Describe", env.Describe(), "callback URL  (not set)")
}

func TestEnvironmentMasksShortKeys(t *testing.T) {
	for _, key := range []string{"abcd", "ab", "é"} {
		env := sim.Environment{APIKey: key, BaseURL: sim.DefaultBaseURL, CaptureDir: "/captures"}

		text := env.Describe()

		smContains(t, "Describe", text, "API key       ****\n")
		smOmits(t, "Describe", text, key)
	}
	env := sim.Environment{APIKey: "ééééé1", CaptureDir: "/captures"}
	smContains(t, "Describe", env.Describe(), "API key       ****ééé1")
}

func TestEnvironmentConfigsRefuseWhatTheLibraryRefuses(t *testing.T) {
	env := sim.Environment{}

	if _, err := env.UnsignedConfig(); !errors.Is(err, payments.ErrInvalidArgument) {
		t.Errorf("UnsignedConfig error = %v, want an invalid argument", err)
	}
	if _, err := env.SignedConfig(); !errors.Is(err, payments.ErrInvalidArgument) {
		t.Errorf("SignedConfig error = %v, want an invalid argument", err)
	}
}

func TestMainRefusesBeforeAnything(t *testing.T) {
	var stdout, stderr bytes.Buffer
	values := smComplete(t)
	values[sim.EnvConnector] = "Example Card"

	code := sim.Main(context.Background(), []string{"check"}, smLookup(values), &stdout, &stderr, sim.Options{})

	if code != 1 || stdout.Len() != 0 {
		t.Errorf("code = %d, stdout %q, want 1 and nothing printed", code, stdout.String())
	}
	smContains(t, "stderr", stderr.String(), "Refused: ", `does not end in "Sim"`)
	smOmits(t, "stderr", stderr.String(), smPassword, smSharedSecret, smAPIKey)
}
