package sim

import (
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
)

// DefaultBaseURL is where the maintainer's Bankart sim connector lives (observed 2026-10-27); a first call
// confirms it. It is the production gateway's address, because Bankart hosts its sim connectors there.
const DefaultBaseURL = bankart.ProductionBaseURL

// DefaultListenPort is the callback listener's port when [EnvListenPort] is not set.
const DefaultListenPort = 8099

// The environment variables the run reads.
const (
	// EnvBaseURL overrides [DefaultBaseURL]; it must be https.
	EnvBaseURL = "BANKART_SIM_BASE_URL"
	// EnvConnector is the connector's name as the portal shows it; it must end in "Sim".
	EnvConnector = "BANKART_SIM_CONNECTOR"
	// EnvAPIKey is the sim connector's API key.
	EnvAPIKey = "BANKART_SIM_API_KEY"
	// EnvUsername is the API user.
	EnvUsername = "BANKART_SIM_USERNAME"
	// EnvPassword is the API user's password.
	EnvPassword = "BANKART_SIM_PASSWORD"
	// EnvSharedSecret is the connector's shared secret, used to sign requests and to verify callbacks.
	EnvSharedSecret = "BANKART_SIM_SHARED_SECRET"
	// EnvCallbackURL is the public https URL the gateway delivers callbacks to, such as a tunnel to the listen
	// command's port.
	EnvCallbackURL = "BANKART_SIM_CALLBACK_URL"
	// EnvCaptureDir is where the listener writes what it receives; it defaults to a directory under the system
	// temporary directory and may never be inside a git working tree.
	EnvCaptureDir = "BANKART_SIM_CAPTURE_DIR"
	// EnvListenPort is the callback listener's port.
	EnvListenPort = "BANKART_SIM_LISTEN_PORT"
)

// Environment is the manual sim connector run's configuration, read from the environment and nowhere else.
//
// Every refusal in [LoadEnvironment] enforces a term of the repository's one exception to "never call a live
// gateway": Bankart hosts its sim connectors on the production host, so the only thing standing between this
// tooling and a production payment is that the credentials belong to a connector whose name ends in "Sim". The
// API key itself carries no such marker, so the connector's name has to be declared alongside it - a
// declaration, not a proof, and the reason a prod connector's key must never be pasted here.
//
// The credentials never appear in any textual form: [Environment.String], [Environment.GoString] and
// [Environment.LogValue] all print [Environment.Describe], which masks the API key to its last four characters
// and omits the password and the shared secret altogether. The fields are exported for the code that must use
// them; do not print them.
type Environment struct {
	// BaseURL is the gateway's API root.
	BaseURL string
	// Connector is the declared connector name; it ends in "Sim".
	Connector    string
	APIKey       string
	Username     string
	Password     string
	SharedSecret string
	// CallbackURL is the public URL callbacks are delivered to; empty when not set.
	CallbackURL string
	// CaptureDir is where the listener writes what it receives; never inside a git working tree.
	CaptureDir string
	// ListenPort is the callback listener's port.
	ListenPort int
}

// LoadEnvironment reads the run's configuration through lookup, which answers a variable's value, or "" when it
// is unset (os.Getenv is the production lookup; tests pass a map's). A value that is only whitespace counts as
// unset, and every value is trimmed.
//
// It refuses, with an error matching [payments.ErrInvalidArgument] whose Field is the variable's name:
//
//   - a run under CI (GitHub Actions sets CI, as do most other runners): a run is started by hand or not at all;
//   - a connector whose name does not end in "Sim" (compared without regard to case), whatever the base URL:
//     the default base URL is the production host;
//   - a base URL that is not https, or has no host;
//   - a capture directory inside a git working tree;
//   - a missing connector, API key, username, password or shared secret;
//   - a listen port outside 1-65535.
func LoadEnvironment(lookup func(name string) string) (Environment, error) {
	get := func(name string) string { return strings.TrimSpace(lookup(name)) }
	if get("CI") != "" {
		return Environment{}, payments.InvalidArgument("CI", "CI is set: the sim connector run is manual only and never runs in CI")
	}
	connector, err := required(get, EnvConnector)
	if err != nil {
		return Environment{}, err
	}
	if !strings.HasSuffix(strings.ToLower(connector), "sim") {
		return Environment{}, payments.InvalidArgument(EnvConnector,
			"%s is %q, which does not end in \"Sim\": only a sim connector's credentials may be used against %s",
			EnvConnector, connector, hostOf(DefaultBaseURL))
	}
	baseURL := DefaultBaseURL
	if v := get(EnvBaseURL); v != "" {
		baseURL = v
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return Environment{}, payments.InvalidArgument(EnvBaseURL, "%s is not a valid URL: %v", EnvBaseURL, err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return Environment{}, payments.InvalidArgument(EnvBaseURL, "%s must be https, was %s", EnvBaseURL, baseURL)
	}
	if parsed.Host == "" {
		return Environment{}, payments.InvalidArgument(EnvBaseURL, "%s has no host: %s", EnvBaseURL, baseURL)
	}
	captureDir := filepath.Join(os.TempDir(), "bankart-sim-captures")
	if v := get(EnvCaptureDir); v != "" {
		captureDir = v
	}
	if InsideGitWorkTree(captureDir) {
		return Environment{}, payments.InvalidArgument(EnvCaptureDir,
			"%s %s is inside a git working tree: captured traffic is never committed, so it is never written where it could be",
			EnvCaptureDir, captureDir)
	}
	env := Environment{
		BaseURL: baseURL, Connector: connector, CallbackURL: get(EnvCallbackURL),
		CaptureDir: captureDir, ListenPort: DefaultListenPort,
	}
	for _, field := range []struct {
		name string
		into *string
	}{{EnvAPIKey, &env.APIKey}, {EnvUsername, &env.Username}, {EnvPassword, &env.Password}, {EnvSharedSecret, &env.SharedSecret}} {
		if *field.into, err = required(get, field.name); err != nil {
			return Environment{}, err
		}
	}
	if v := get(EnvListenPort); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Environment{}, payments.InvalidArgument(EnvListenPort, "%s must be a port number from 1 to 65535, was %q", EnvListenPort, v)
		}
		env.ListenPort = port
	}
	return env, nil
}

func required(get func(string) string, name string) (string, error) {
	value := get(name)
	if value == "" {
		return "", payments.InvalidArgument(name, "%s is not set", name)
	}
	return value, nil
}

func hostOf(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
		return u.Host
	}
	return rawURL
}

// SignedConfig is the client configuration that signs its requests with the shared secret.
func (e Environment) SignedConfig() (bankart.Config, error) {
	cfg, err := e.UnsignedConfig()
	if err != nil {
		return bankart.Config{}, err
	}
	return cfg.WithSharedSecret(e.SharedSecret), nil
}

// UnsignedConfig is the client configuration without a signature; the status command compares a signed lookup
// with this one (README open question 5).
func (e Environment) UnsignedConfig() (bankart.Config, error) {
	return bankart.ConfigOf(e.BaseURL, e.APIKey, e.Username, e.Password)
}

// RequireCallbackURL is the callback URL, or a refusal when it is not set: debit and refund need a public URL for
// the gateway to deliver the callback to.
func (e Environment) RequireCallbackURL() (string, error) {
	if e.CallbackURL == "" {
		return "", payments.InvalidArgument(EnvCallbackURL,
			"%s is not set: the gateway needs a public URL to deliver the callback to, such as a tunnel to the listen command's port",
			EnvCallbackURL)
	}
	return e.CallbackURL, nil
}

// Describe is the configuration as the check command prints it: no password, no shared secret, and the API key
// reduced to its last four characters.
func (e Environment) Describe() string {
	callback := e.CallbackURL
	if callback == "" {
		callback = "(not set)"
	}
	captureDir := e.CaptureDir
	if abs, err := filepath.Abs(captureDir); err == nil {
		captureDir = abs
	}
	return "base URL      " + e.BaseURL + "\n" +
		"connector     " + e.Connector + "\n" +
		"API key       " + mask(e.APIKey) + "\n" +
		"API user      " + e.Username + "\n" +
		"callback URL  " + callback + "\n" +
		"capture dir   " + captureDir + "\n" +
		"listen port   " + strconv.Itoa(e.ListenPort)
}

// String is [Environment.Describe], so that printing an Environment with %v or %+v cannot leak a credential.
func (e Environment) String() string { return e.Describe() }

// GoString is [Environment.Describe], so that %#v cannot leak a credential either.
func (e Environment) GoString() string { return e.Describe() }

// LogValue is [Environment.Describe], so that logging an Environment with log/slog cannot leak a credential.
func (e Environment) LogValue() slog.Value { return slog.StringValue(e.Describe()) }

// InsideGitWorkTree reports whether dir, or any directory above it, holds a .git entry, resolved against the
// absolute, cleaned path so that a directory that does not exist yet is judged by where it would be.
func InsideGitWorkTree(dir string) bool {
	p, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	for {
		if _, err := os.Stat(filepath.Join(p, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}

// mask shows only the last four characters of a secret, or none of them when it is that short.
func mask(value string) string {
	runes := []rune(value)
	if len(runes) <= 4 {
		return "****"
	}
	return "****" + string(runes[len(runes)-4:])
}
