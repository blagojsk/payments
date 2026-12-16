package sim

import (
	"bytes"
	"errors"
	"testing"

	"github.com/blagojsk/payments/golang/payments/bankart"
)

// report prints what the library failed with and carries on, and returns what is the run's own: an error that is
// not the library's is not evidence about the gateway.
func TestReportReturnsWhatIsNotTheLibrarys(t *testing.T) {
	own := errors.New("not from the library")
	var out bytes.Buffer

	if err := smReport(&out, own); !errors.Is(err, own) || out.Len() != 0 {
		t.Errorf("report(%v) = %v, printed %q; want the error returned and nothing printed", own, err, out.String())
	}
	if err := smReport(&out, &bankart.TransportError{Message: "down"}); err != nil || out.String() != "failed       TransportError: down\n" {
		t.Errorf("report(TransportError) = %v, printed %q", err, out.String())
	}
}

func smReport(out *bytes.Buffer, err error) error { return report(out, err) }

func TestHostOfFallsBackToTheTextItWasGiven(t *testing.T) {
	if got := hostOf("not a url"); got != "not a url" {
		t.Errorf("hostOf = %q", got)
	}
	if got := hostOf("https://gateway.bankart.si/api/v3"); got != "gateway.bankart.si" {
		t.Errorf("hostOf = %q", got)
	}
}
