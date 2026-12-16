package fixtures_test

import (
	"strings"
	"testing"

	"github.com/blagojsk/payments/golang/internal/fixtures"
)

func TestBankartLoadsARecordedPayload(t *testing.T) {
	if got := fixtures.Bankart("status-success.json"); !strings.Contains(got, "{") {
		t.Fatalf("expected a JSON document, got %q", got)
	}
}

func TestLoadPanicsOnAMissingFixture(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic for a missing fixture")
		}
	}()
	fixtures.Load("bankart/fixtures/does-not-exist.json")
}
