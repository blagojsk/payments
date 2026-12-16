package bankart

import (
	"net/url"
	"strings"
	"time"

	"github.com/blagojsk/payments/golang/payments"
)

// ProductionBaseURL is the production gateway's API root.
const ProductionBaseURL = "https://gateway.bankart.si/api/v3"

// DefaultTimeout is the per-request timeout of the constructors that do not take one.
const DefaultTimeout = 30 * time.Second

// Config is everything the client needs to reach one connector.
//
// SharedSecret may be empty: request signing is a per-connector setting ("API: Enable Request Signing") that the
// gateway administrators control, and the docs describe it as optional-but-recommended. Notification verification,
// however, needs it regardless, since the gateway signs its notifications with the same secret.
type Config struct {
	// BaseURL is the API root including the version path, e.g. https://gateway.bankart.si/api/v3. A trailing slash
	// is trimmed by the constructors.
	BaseURL string
	// APIKey is the connector's API key, which appears in every request path.
	APIKey string
	// Username and Password are the API user's HTTP Basic credentials.
	Username string
	Password string
	// SharedSecret is the connector shared secret for request signing; empty disables the X-Signature header.
	SharedSecret string
	// Timeout is the per-request timeout; positive.
	Timeout time.Duration
}

// NewConfig validates and normalises a configuration: every credential must be non-blank, the base URL must parse
// and the timeout must be positive. A trailing slash on the base URL is removed, because it would produce
// "//transaction/..." in both the URL and the signed URI, and the second of those fails in a way that points
// nowhere near the cause.
func NewConfig(baseURL, apiKey, username, password, sharedSecret string, timeout time.Duration) (Config, error) {
	if baseURL == "" {
		return Config{}, payments.InvalidArgument("baseUrl", "baseUrl must not be null")
	}
	if _, err := url.ParseRequestURI(baseURL); err != nil {
		return Config{}, payments.InvalidArgument("baseUrl", "baseUrl is not a valid URL: %v", err)
	}
	for _, c := range []struct{ value, name string }{{apiKey, "apiKey"}, {username, "username"}, {password, "password"}} {
		if err := payments.RequireText(c.value, c.name); err != nil {
			return Config{}, err
		}
	}
	if timeout <= 0 {
		return Config{}, payments.InvalidArgument("timeout", "timeout must be positive")
	}
	return Config{
		BaseURL: strings.TrimSuffix(baseURL, "/"), APIKey: apiKey, Username: username, Password: password,
		SharedSecret: sharedSecret, Timeout: timeout,
	}, nil
}

// ProductionConfig is the production gateway, with signing enabled.
func ProductionConfig(apiKey, username, password, sharedSecret string) (Config, error) {
	return NewConfig(ProductionBaseURL, apiKey, username, password, sharedSecret, DefaultTimeout)
}

// ConfigOf is a configuration for any base URL with signing off and the default timeout.
func ConfigOf(baseURL, apiKey, username, password string) (Config, error) {
	return NewConfig(baseURL, apiKey, username, password, "", DefaultTimeout)
}

// WithSharedSecret returns a copy that signs with secret; an empty secret turns signing off.
func (c Config) WithSharedSecret(secret string) Config {
	c.SharedSecret = secret
	return c
}

// WithTimeout returns a copy with the given per-request timeout, or an error if it is not positive.
func (c Config) WithTimeout(timeout time.Duration) (Config, error) {
	if timeout <= 0 {
		return Config{}, payments.InvalidArgument("timeout", "timeout must be positive")
	}
	c.Timeout = timeout
	return c, nil
}

// SignsRequests reports whether outbound requests carry an X-Signature.
func (c Config) SignsRequests() bool { return c.SharedSecret != "" }
