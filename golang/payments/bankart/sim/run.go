package sim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
)

// ErrUsage is returned by [Run] after it has printed the usage text, for a command it does not know or one given
// the wrong arguments. A run with no arguments at all is a request for the usage text, not an error.
var ErrUsage = errors.New("usage")

// idStamp is the Go spelling of yyyyMMdd-HHmmss, the timestamp in the transaction ids this run chooses.
const idStamp = "20060102-150405"

// Options are the seams of a run. The zero value is the real thing: the wall clock, a real HTTP client and a
// real listener. Tests substitute an httptest gateway through NewClient and a loopback listener through Listen,
// so nothing in this package's tests reaches a non-loopback host.
type Options struct {
	// Clock stamps the transaction ids and the captures; nil means [bankart.SystemClock].
	Clock bankart.Clock
	// NewClient builds the client for a configuration; nil means [bankart.NewClient]. The status command builds
	// two (signed and unsigned), which is why this is a factory and not a single client.
	NewClient func(bankart.Config) (*bankart.Client, error)
	// Listen opens the listener of the listen command on a TCP address; nil means [net.Listen]. The address it
	// is given is on loopback.
	Listen func(address string) (net.Listener, error)
}

func (o Options) clock() bankart.Clock {
	if o.Clock == nil {
		return bankart.SystemClock
	}
	return o.Clock
}

func (o Options) newClient(config bankart.Config) (*bankart.Client, error) {
	if o.NewClient == nil {
		return bankart.NewClient(config)
	}
	return o.NewClient(config)
}

func (o Options) listen(address string) (net.Listener, error) {
	if o.Listen == nil {
		return net.Listen("tcp", address)
	}
	return o.Listen(address)
}

// Main is the whole of the command-line entry point except the wiring of the process: it takes the arguments,
// an environment lookup (os.Getenv in production) and the two output streams, and returns the exit code.
//
// No arguments prints the usage text and exits 0 without reading the environment, so asking for help needs no
// credentials. Anything else loads the environment first, so a refusal (CI set, a connector that does not end in
// "Sim", a capture directory inside a git working tree, a missing credential) stops the run before it can touch
// the network. Exit codes: 0 done, 1 refused or failed, 2 usage.
func Main(ctx context.Context, args []string, lookup func(string) string, stdout, stderr io.Writer, options Options) int {
	if len(args) == 0 {
		usage(stdout)
		return 0
	}
	env, err := LoadEnvironment(lookup)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "Refused: "+err.Error())
		return 1
	}
	err = Run(ctx, args, env, stdout, options)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrUsage):
		return 2
	case errors.Is(err, payments.ErrInvalidArgument):
		_, _ = fmt.Fprintln(stderr, "Refused: "+err.Error())
	default:
		_, _ = fmt.Fprintln(stderr, "Error: "+err.Error())
	}
	return 1
}

// Run executes one command of the manual sim connector run, writing what it observes to out.
//
// The commands, and the README open question each one settles (the checklist is
// docs/sim-connector.md):
//
//	check                                   print the resolved configuration, no network
//	listen                                  record callbacks on the listen port until ctx is done
//	debit [amount] [currency]               start a hosted-page debit (default 1.00 EUR)
//	status <merchantTransactionId>          signed, then unsigned, status lookup
//	refund <debitUuid> <amount> <currency>  refund a completed debit
//
// A refused request is the evidence, not a failure of the run: an errorCode 1004 is the gateway saying the
// signature was wrong, and that is exactly what a signing question wants to hear. So a gateway refusal
// ([*bankart.APIError]) and any other [bankart.ErrBankart] failure are printed and Run carries on, returning nil.
// What Run returns is an error of its own: a refusal of the arguments or the environment (matching
// [payments.ErrInvalidArgument]), [ErrUsage], or a failure of the listener.
func Run(ctx context.Context, args []string, env Environment, out io.Writer, options Options) error {
	if len(args) == 0 {
		usage(out)
		return nil
	}
	rest := args[1:]
	switch args[0] {
	case "check":
		_, err := fmt.Fprintln(out, env.Describe())
		return err
	case "listen":
		return listen(ctx, env, out, options)
	case "debit":
		return debit(ctx, env, rest, out, options)
	case "status":
		if len(rest) != 1 {
			return usageError(out)
		}
		return status(ctx, env, rest[0], out, options)
	case "refund":
		if len(rest) != 3 {
			return usageError(out)
		}
		return refund(ctx, env, rest, out, options)
	}
	return usageError(out)
}

func usageError(out io.Writer) error {
	usage(out)
	return ErrUsage
}

func listen(ctx context.Context, env Environment, out io.Writer, options Options) error {
	ln, err := options.listen("127.0.0.1:" + strconv.Itoa(env.ListenPort))
	if err != nil {
		return fmt.Errorf("listen on port %d: %w", env.ListenPort, err)
	}
	return NewCallbackRecorder(env, options.clock(), out).Serve(ctx, ln)
}

// debit settles README open questions 2, 3 and 6, and the base URL: a signed POST the gateway accepts settles them.
func debit(ctx context.Context, env Environment, args []string, out io.Writer, options Options) error {
	amountText, currency := "1.00", "EUR"
	if len(args) > 0 {
		amountText = args[0]
	}
	if len(args) > 1 {
		currency = args[1]
	}
	amount, err := payments.ParseDecimal(amountText)
	if err != nil {
		return payments.InvalidArgument("amount", "amount %q is not a decimal number", amountText)
	}
	callbackURL, err := env.RequireCallbackURL()
	if err != nil {
		return err
	}
	// The callback URL carries a query string on purpose (README question 4); the browser returns must not be
	// appended after it, so they hang off the bare origin and land on the recorder as empty-bodied GETs.
	callback, err := url.Parse(callbackURL)
	if err != nil || callback.Scheme == "" || callback.Host == "" {
		return payments.InvalidArgument(EnvCallbackURL, "%s must be an absolute URL, was %q", EnvCallbackURL, callbackURL)
	}
	origin := callback.Scheme + "://" + callback.Host
	merchantTransactionID := "sim-" + options.clock().Now().UTC().Format(idStamp)
	request, err := bankart.NewPaymentRequestBuilder(merchantTransactionID, amount, currency).
		CallbackURL(callbackURL).
		SuccessURL(origin + "/return/success").
		CancelURL(origin + "/return/cancel").
		ErrorURL(origin + "/return/error").
		Description("payments library sim connector run").
		Language("en").
		// The Bankart sim connector refuses a debit without these (error 1002, observed 2026-10-28): they are the
		// EMV 3-D Secure fields the onboarding guide's section 3.4 lists. Placeholder values, shaped like the
		// guide's own JSON examples, and no real person's data.
		Customer(bankart.Customer{
			FirstName: "Sim", LastName: "Run",
			BillingAddress1: "Test Street 1", BillingCity: "Skopje", BillingPostcode: "1000", BillingCountry: "MK",
			Email: "sim-run@example.com",
		}).
		Build()
	if err != nil {
		return err
	}
	client, err := signedClient(env, options)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "debit %s %s as %s\n", amount, currency, merchantTransactionID)
	response, err := client.Debit(ctx, request)
	if err != nil {
		return report(out, err)
	}
	_, _ = fmt.Fprintf(out, "success      %t\n", response.Success)
	_, _ = fmt.Fprintf(out, "returnType   %s\n", response.ReturnType.Wire())
	_, _ = fmt.Fprintf(out, "uuid         %s\n", response.UUID)
	_, _ = fmt.Fprintf(out, "redirectUrl  %s\n", response.RedirectURL)
	for _, e := range response.Errors {
		_, _ = fmt.Fprintf(out, "error        %d %s / adapter %s %s\n", e.ErrorCode, e.ErrorMessage, e.AdapterCode, e.AdapterMessage)
	}
	_, _ = fmt.Fprintln(out, "-> open redirectUrl, pay with a Bankart test card, then watch the listener")
	return nil
}

// status is README open question 5: the same lookup signed and unsigned, two of the five lookups a minute
// allowed per identifier.
func status(ctx context.Context, env Environment, merchantTransactionID string, out io.Writer, options Options) error {
	signed, err := signedClient(env, options)
	if err != nil {
		return err
	}
	unsignedConfig, err := env.UnsignedConfig()
	if err != nil {
		return err
	}
	unsigned, err := options.newClient(unsignedConfig)
	if err != nil {
		return err
	}
	for _, lookup := range []struct {
		label  string
		client *bankart.Client
	}{{"signed GET:", signed}, {"unsigned GET:", unsigned}} {
		_, _ = fmt.Fprintln(out, lookup.label)
		response, err := lookup.client.StatusByMerchantTransactionID(ctx, merchantTransactionID)
		if err != nil {
			if err := report(out, err); err != nil {
				return err
			}
			continue
		}
		_, _ = fmt.Fprintf(out, "  success            %t\n", response.Success)
		_, _ = fmt.Fprintf(out, "  transactionStatus  %s\n", response.TransactionStatus)
		_, _ = fmt.Fprintf(out, "  uuid               %s\n", response.UUID)
		_, _ = fmt.Fprintf(out, "  referenceUuid      %s\n", response.ReferenceUUID)
		for _, e := range response.Errors {
			_, _ = fmt.Fprintf(out, "  error              %s %s\n", e.Code, e.Message)
		}
	}
	return nil
}

// refund: the refund's own callback answers whether a callback carries referenceUuid.
func refund(ctx context.Context, env Environment, args []string, out io.Writer, options Options) error {
	debitUUID, amountText, currency := args[0], args[1], args[2]
	amount, err := payments.ParseDecimal(amountText)
	if err != nil {
		return payments.InvalidArgument("amount", "amount %q is not a decimal number", amountText)
	}
	callbackURL, err := env.RequireCallbackURL()
	if err != nil {
		return err
	}
	merchantTransactionID := "sim-refund-" + options.clock().Now().UTC().Format(idStamp)
	request, err := bankart.NewRefundRequest(merchantTransactionID, debitUUID, amount, currency)
	if err != nil {
		return err
	}
	request.CallbackURL = callbackURL
	request.Description = "payments library sim connector run"
	client, err := signedClient(env, options)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "refund %s %s of %s as %s\n", amount, currency, debitUUID, merchantTransactionID)
	response, err := client.Refund(ctx, request)
	if err != nil {
		return report(out, err)
	}
	_, _ = fmt.Fprintf(out, "success      %t\n", response.Success)
	_, _ = fmt.Fprintf(out, "returnType   %s\n", response.ReturnType.Wire())
	_, _ = fmt.Fprintf(out, "uuid         %s\n", response.UUID)
	for _, e := range response.Errors {
		_, _ = fmt.Fprintf(out, "error        %d %s\n", e.ErrorCode, e.ErrorMessage)
	}
	return nil
}

func signedClient(env Environment, options Options) (*bankart.Client, error) {
	config, err := env.SignedConfig()
	if err != nil {
		return nil, err
	}
	return options.newClient(config)
}

// report prints a gateway refusal or any other failure of the library and returns nil: a refused request is the
// evidence, not a failure of the run. An error of any other kind is the run's own and is returned.
func report(out io.Writer, err error) error {
	var refused *bankart.APIError
	switch {
	case errors.As(err, &refused) && refused.OutcomeUnknown:
		_, _ = fmt.Fprintf(out, "no verdict   HTTP %d, outcome unknown: %s\n", refused.HTTPStatus, refused.Message)
		_, _ = fmt.Fprintf(out, "raw body     %s\n", refused.RawBody)
		return nil
	case errors.As(err, &refused):
		_, _ = fmt.Fprintf(out, "refused      HTTP %d, errorCode %d: %s\n", refused.HTTPStatus, refused.ErrorCode, refused.Message)
		_, _ = fmt.Fprintf(out, "raw body     %s\n", refused.RawBody)
		return nil
	case errors.Is(err, bankart.ErrBankart):
		_, _ = fmt.Fprintf(out, "failed       %s: %s\n", strings.TrimPrefix(fmt.Sprintf("%T", err), "*bankart."), err.Error())
		return nil
	}
	return err
}

func usage(out io.Writer) {
	_, _ = fmt.Fprintf(out, `Manual Bankart sim connector run. Bankart sim connector credentials only; never in CI.
Environment: %s (must end in "Sim"), %s, %s, %s, %s;
optional %s (default %s), %s, %s, %s.

  check                                   print the resolved configuration, no network
  listen                                  record callbacks on the listen port
  debit [amount] [currency]               start a hosted-page debit (default 1.00 EUR)
  status <merchantTransactionId>          signed, then unsigned, status lookup
  refund <debitUuid> <amount> <currency>  refund a completed debit

The run checklist is docs/sim-connector.md.
`, EnvConnector, EnvAPIKey, EnvUsername, EnvPassword, EnvSharedSecret,
		EnvBaseURL, DefaultBaseURL, EnvCallbackURL, EnvCaptureDir, EnvListenPort)
}
