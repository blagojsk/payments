package bankart_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
)

const clBase = "https://gateway.bankart.si/api/v3"

func clMustConfig(t *testing.T, baseURL, apiKey, username, password string) bankart.Config {
	t.Helper()
	config, err := bankart.ConfigOf(baseURL, apiKey, username, password)
	if err != nil {
		t.Fatalf("ConfigOf: %v", err)
	}
	return config
}

func clInvalidArgumentNaming(t *testing.T, err error, field string) {
	t.Helper()
	if !errors.Is(err, payments.ErrInvalidArgument) {
		t.Fatalf("err = %v, want an invalid-argument error", err)
	}
	var invalid *payments.InvalidArgumentError
	if !errors.As(err, &invalid) || invalid.Field != field {
		t.Fatalf("err = %v, want Field %q", err, field)
	}
	if !strings.Contains(err.Error(), field) {
		t.Fatalf("message %q does not name %q", err, field)
	}
}

func TestConfig(t *testing.T) {
	t.Run("production points at the documented endpoint", func(t *testing.T) {
		config, err := bankart.ProductionConfig("key", "user", "pass", "secret")
		if err != nil {
			t.Fatal(err)
		}

		if config.BaseURL != "https://gateway.bankart.si/api/v3" {
			t.Errorf("BaseURL = %q", config.BaseURL)
		}
		if bankart.ProductionBaseURL != clBase {
			t.Errorf("ProductionBaseURL = %q", bankart.ProductionBaseURL)
		}
		if !config.SignsRequests() {
			t.Error("a production configuration with a secret does not sign")
		}
		if config.Timeout != 30*time.Second || bankart.DefaultTimeout != 30*time.Second {
			t.Errorf("Timeout = %v, DefaultTimeout = %v", config.Timeout, bankart.DefaultTimeout)
		}
	})

	t.Run("a trailing slash is trimmed, since it would corrupt the signed URI as well as the URL", func(t *testing.T) {
		config := clMustConfig(t, "https://gateway.bankart.si/api/v3/", "key", "user", "pass")

		if config.BaseURL != "https://gateway.bankart.si/api/v3" {
			t.Fatalf("BaseURL = %q", config.BaseURL)
		}
	})

	t.Run("signing is off until a secret is given", func(t *testing.T) {
		unsigned := clMustConfig(t, clBase, "key", "user", "pass")

		if unsigned.SignsRequests() {
			t.Error("a configuration without a secret signs")
		}
		if unsigned.WithSharedSecret("").SignsRequests() {
			t.Error("an empty secret turns signing on")
		}
		signed := unsigned.WithSharedSecret("secret")
		if !signed.SignsRequests() || signed.SharedSecret != "secret" {
			t.Errorf("WithSharedSecret: signs = %v, secret = %q", signed.SignsRequests(), signed.SharedSecret)
		}
		if unsigned.SharedSecret != "" {
			t.Error("WithSharedSecret changed the receiver")
		}
	})

	t.Run("withers keep everything else", func(t *testing.T) {
		production, err := bankart.ProductionConfig("key", "user", "pass", "secret")
		if err != nil {
			t.Fatal(err)
		}
		config, err := production.WithTimeout(5 * time.Second)
		if err != nil {
			t.Fatal(err)
		}

		if config.Timeout != 5*time.Second {
			t.Errorf("Timeout = %v", config.Timeout)
		}
		if config.APIKey != "key" || config.Username != "user" || config.Password != "pass" ||
			config.SharedSecret != "secret" || config.BaseURL != clBase {
			t.Errorf("WithTimeout lost a field: %+v", config)
		}
		if config.WithSharedSecret("other").Timeout != 5*time.Second {
			t.Error("WithSharedSecret lost the timeout")
		}
		if production.Timeout != bankart.DefaultTimeout {
			t.Error("WithTimeout changed the receiver")
		}
	})

	t.Run("rejects incomplete credentials", func(t *testing.T) {
		_, err := bankart.ConfigOf(clBase, "", "user", "pass")
		clInvalidArgumentNaming(t, err, "apiKey")

		_, err = bankart.ConfigOf(clBase, "key", " ", "pass")
		clInvalidArgumentNaming(t, err, "username")

		_, err = bankart.ConfigOf(clBase, "key", "user", "")
		clInvalidArgumentNaming(t, err, "password")

		_, err = bankart.ConfigOf("", "key", "user", "pass")
		clInvalidArgumentNaming(t, err, "baseUrl")
	})

	t.Run("rejects a base URL that is not a URL", func(t *testing.T) {
		for _, bad := range []string{"not a url", "gateway.bankart.si/api/v3", "://nope", "%zz"} {
			_, err := bankart.ConfigOf(bad, "key", "user", "pass")
			clInvalidArgumentNaming(t, err, "baseUrl")
		}
	})

	t.Run("rejects a non-positive timeout", func(t *testing.T) {
		config := clMustConfig(t, clBase, "key", "user", "pass")

		for _, timeout := range []time.Duration{0, -time.Second} {
			if _, err := config.WithTimeout(timeout); !errors.Is(err, payments.ErrInvalidArgument) {
				t.Errorf("WithTimeout(%v) err = %v", timeout, err)
			}
			_, err := bankart.NewConfig(clBase, "key", "user", "pass", "", timeout)
			clInvalidArgumentNaming(t, err, "timeout")
		}
	})

	t.Run("NewConfig keeps every field it is given", func(t *testing.T) {
		config, err := bankart.NewConfig(clBase+"/", "key", "user", "pass", "secret", 7*time.Second)
		if err != nil {
			t.Fatal(err)
		}

		want := bankart.Config{
			BaseURL: clBase, APIKey: "key", Username: "user", Password: "pass", SharedSecret: "secret", Timeout: 7 * time.Second,
		}
		if config != want {
			t.Fatalf("config = %+v, want %+v", config, want)
		}
	})
}

func TestClientConstruction(t *testing.T) {
	config := clMustConfig(t, clBase, "key", "user", "pass")

	t.Run("the client refuses to be built without its collaborators", func(t *testing.T) {
		_, err := bankart.NewClientWith(config, nil, bankart.SystemClock)
		clInvalidArgumentNaming(t, err, "httpClient")

		_, err = bankart.NewClientWith(config, http.DefaultClient, nil)
		clInvalidArgumentNaming(t, err, "clock")
	})

	t.Run("the default client keeps the configuration it was built with", func(t *testing.T) {
		client, err := bankart.NewClient(config)
		if err != nil {
			t.Fatal(err)
		}

		if client.Config() != config {
			t.Fatalf("Config() = %+v, want %+v", client.Config(), config)
		}
	})

	t.Run("a client built with a secret and one built without are both valid", func(t *testing.T) {
		if _, err := bankart.NewClientWith(config.WithSharedSecret("secret"), http.DefaultClient, bankart.SystemClock); err != nil {
			t.Errorf("signing client: %v", err)
		}
		if _, err := bankart.NewClientWith(config, http.DefaultClient, bankart.SystemClock); err != nil {
			t.Errorf("unsigned client: %v", err)
		}
	})
}
