# payments

A provider-neutral payments SPI for Go and Java, with a **Bankart** adapter under it (the IXOPAY-based gateway NLB
fronts in the region).

> **Not affiliated with Bankart, NLB or IXOPAY.** This is an independent, unofficial client written
> against the provider's published material — its public documentation and OpenAPI specification. It is not
> endorsed, supported, certified or reviewed by anyone. The names are used only to
> say which gateway the artifact speaks to. For contractual or certification questions, talk to your
> integration engineer, not to this repository.

**Requires Go 1.27 or newer, or Java 25 or newer.** The examples below are Go; see [Java](#java) for the Maven
artifacts, which hold the same SPI and the same behaviour.

Three words recur below, and they mean one thing each. The **prod connector** is Bankart production. The **sim
connector** is Bankart's Sim connector on `gateway.bankart.si` (package `payments/bankart/sim`, environment
variables `BANKART_SIM_*`, transaction ids prefixed `sim-`). A **virtual connector** is your own test-only
connector, the thing `payments/paymentstest` lets you stand up in a test.

## Packages

One module, `github.com/blagojsk/payments/golang`, and five packages in it:

| Package | What it gives you | Dependencies |
|---|---|---|
| `payments` | The SPI (`payments.Provider`), the values, the events, the typed refusals, exact decimals | **none** |
| `payments/paymentstest` | `paymentstest.Recording`, a recording test double: the virtual connector | **none** |
| `payments/bankart` | The Bankart Transaction API v3 client, its notification verifier and parser, and its `PaymentProvider` | **none** |
| `payments/bankart/signing` | The request signature: sign an outbound request, verify an inbound one | **none** |
| `payments/bankart/sim` | The tooling for a manual run against the sim connector | **none** |

**The standard library only, and no entry in `go.mod`.** That is the promise, not a nicety: a payments library is
the last place to inherit somebody else's supply chain, and a consumer's `go.sum` should not grow because it
imported a gateway client. `payments/bankart` reads and writes JSON with its own small reader and writer
rather than `encoding/json`, which offers neither document-order keys, nor decimals that keep their scale (`9.99`
is not `9.990`), nor a depth cap. The signed body is exactly the bytes the writer produced, so its field order is
part of the contract.

Take `payments` and `payments/bankart`, plus `payments/paymentstest` in your tests. They are one module at one
version, so they can never be mixed across versions.

## Install

```bash
go get github.com/blagojsk/payments/golang@<version>
```

The module lives in the `golang/` subdirectory of the repository, so its versions are tagged `golang/vX.Y.Z`:
for the tag `golang/v1.2.3` you ask for `@v1.2.3`.

## Java

The same library ships as two Maven artifacts from `java/`, published to Maven Central:
`net.simonovski:payments-core` (the counterpart of `payments`, with `paymentstest`'s recording double) and
`net.simonovski:payments-bankart` (the counterpart of `payments/bankart` and `payments/bankart/signing`). Java and Go
are maintained together at behavioural parity, proven by the shared fixtures in `testdata/`, and versioned separately:
Java releases are `vX.Y.Z` tags, Go releases are `golang/vX.Y.Z`. Requires Java 25 or newer. Neither artifact has a
runtime dependency; `payments-bankart` depends on `payments-core` alone.

```xml
<dependency>
    <groupId>net.simonovski</groupId>
    <artifactId>payments-core</artifactId>
    <version>${payments.version}</version>
</dependency>

<dependency>
    <groupId>net.simonovski</groupId>
    <artifactId>payments-bankart</artifactId>
    <version>${payments.version}</version>
</dependency>
```

Take `payments.version` from the latest `vX.Y.Z` release; both artifacts are released together at one number.

## The SPI in one page

```go
// package payments
type Provider interface {
	ID() string
	Capabilities() []Capability
	StartCheckout(intent PaymentIntent) (RedirectTarget, error)
	HandleWebhook(webhook InboundWebhook) (Event, error)
	Reconcile(subscriptionRef string) (SubscriptionSnapshot, error)
	CancelSubscription(subscriptionRef string, atPeriodEnd bool) (SubscriptionSnapshot, error)
	Refund(request RefundRequest) (RefundReceipt, error)
}
```

**Ask `Capabilities`, do not guess.** Calling an operation whose capability a provider does not declare is an
`*payments.UnsupportedCapabilityError` naming the capability — never a nil result, never a no-op, never a
plausible-looking result that quietly did nothing. `payments.Supports(provider, capability)` is the one-line
question:

```go
// cancelOrHold cancels at the end of the paid period when the provider can, and otherwise reports that the
// consumer has to hold the cancellation itself.
func cancelOrHold(p payments.Provider, subscriptionRef string) (held bool, err error) {
	if payments.Supports(p, payments.CapabilityCancelAtPeriodEnd) {
		_, err = p.CancelSubscription(subscriptionRef, true)
		return false, err
	}
	// Keep the cancellation, and call CancelSubscription(ref, false) on the day the paid period ends.
	return true, nil
}
```

### What Bankart declares

| Capability | Bankart |
|---|---|
| `payments.CapabilityHostedCheckout` | yes |
| `payments.CapabilityRecurringCheckout` | yes — needs a `payments.Recurrence`; it has no plan catalogue |
| `payments.CapabilityMachinePaymentURL` | no — no non-browser rail |
| `payments.CapabilityWebhookSignature` | yes |
| `payments.CapabilityRefund` | yes |
| `payments.CapabilitySubscriptions` | yes — the schedule API |
| `payments.CapabilityCancelAtPeriodEnd` | **no** — `cancelSchedule` takes no such flag anywhere in the spec |
| `payments.CapabilityPlanChange` | yes — `updateSchedule` |
| `payments.CapabilityReconcile` | yes — `showSchedule` |
| `payments.CapabilityTokenization` | yes — register/deregister |

**Bankart cannot cancel at the end of a paid period**: its schedule API has no deferral. That absence is the
point of asking rather than assuming: `CancelSubscription(ref, true)` on Bankart returns an error instead of
cancelling immediately and calling it done, which would take away access somebody paid for. A consumer that owes
a subscriber the time they paid for has to hold the cancellation itself and call `CancelSubscription(ref, false)`
when the period ends.

A schedule's status reaches the SPI as a `payments.SubscriptionStatus`:

| Bankart schedule status | `payments.SubscriptionStatus` |
|---|---|
| `ACTIVE` | `payments.StatusActive` |
| `PAUSED` | `payments.StatusPaused` |
| `CANCELLED` | `payments.StatusCancelled` |
| `ERROR` | `payments.StatusPastDue` — billing is failing while the schedule is alive and can be updated |
| `CREATE-PENDING` | `payments.StatusIncomplete` |
| `NON-EXISTING`, anything unrecognised | `payments.StatusUnknown` |

`ERROR` is the one that took a decision. It is not `StatusUnknown`, which is reserved for a status the SPI does
not model, and it is not cancelled or expired, which would revoke access over something the gateway has not
called terminal.

**Money** is a `payments.Decimal` plus an ISO 4217 code, everywhere. Providers disagree with each other and with
themselves about amounts — Bankart takes decimal strings — and converting is the adapter's job, done once where
the resource is known. A `Decimal` is exact (a `math/big` integer and a scale, never a `float64`) and keeps its
scale. `payments.Money` has no arithmetic: adding, prorating and converting are product decisions, and a
convenient `Add` would be making them for you.

**Events are one vocabulary over every provider.** `payments.Event` is a closed family: the interface has an
unexported method, so every event is in package `payments`. Go cannot check a type switch for exhaustiveness the
way a sealed interface can be checked, so keep a `default` for the day a sixteenth appears.

| | |
|---|---|
| `CheckoutCompleted` | the buyer finished and the provider considers it paid |
| `PaymentSucceeded` / `PaymentFailed` | money moved, or one attempt did not |
| `SubscriptionCreated` / `SubscriptionRenewed` / `SubscriptionPlanChanged` / `SubscriptionCancelled` / `SubscriptionExpired` | the lifecycle |
| `DunningExhausted` | retries are over — **terminal**, unlike `PaymentFailed` |
| `TrialStarted` / `TrialEnding` | where a provider reports them |
| `Refunded`, `ChargebackOpened`, `ChargebackReversed` | audit facts |
| `UnknownEvent` | verified, but not something this SPI models |

Every event holds the same `Header` (`payments.EventID(e)`, `payments.Acknowledgement(e)`, the raw payload as
received); the rest is per type. Every event and snapshot has a builder, so a suite can construct any of them.

**What Bankart can say.** It has no schedule notification: a recurring charge arrives as an ordinary transaction
callback carrying a populated `scheduleData`. So `SubscriptionPlanChanged`, `SubscriptionExpired`,
`DunningExhausted`, `TrialStarted` and `TrialEnding` are never produced from a Bankart webhook; a hosted debit
arrives as `PaymentSucceeded` (match it on `MerchantReference`), and `CheckoutCompleted` only for a completed
hosted register; a paused schedule, and a preauthorization that reserved funds and settled nothing, arrive as
`UnknownEvent` rather than as something a consumer would grant access on.

Two properties your handler must have, and neither is optional:

1. **Idempotent on `payments.EventID(event)`.** The same event arrives more than once; that is what a retry
   schedule does when an acknowledgement is slow or lost.
2. **Able to move backwards as well as forwards.** An event older than the state you hold is a late
   redelivery, not a contradiction — and a Bankart transaction going from failed to successful for the same
   reference is documented behaviour, not a replay. Let the newest fact win.

Answer the request with `payments.Acknowledgement(event)`, **after** the event is durably recorded. Bankart
requires HTTP 200 with the literal body `OK` and retries for seven days on anything else. The right text travels
on the event so your handler need not know which provider it is serving.

Where those two properties are not enough — an endpoint that was down, a provider that documents fewer
events than it sends — `Reconcile(subscriptionRef)` answers with the current truth instead of a history.

Every `payments.Provider` is safe for concurrent use: build one and share it. The SPI takes no `context.Context`,
so `bankart.PaymentProvider` runs each call under a background context bounded by `Config.Timeout`; a caller who
needs cancellation reaches below the SPI to `bankart.Client`, whose methods all take one.

## What fails and what does not

| Situation | Result |
|---|---|
| The instrument declined | `*payments.DeclinedError` — tell the buyer; `DeclineCode` is what to branch on |
| Request rejected, unauthorised, rate-limited | `*payments.ProviderError`, `OutcomeUnknown == false` — safe to correct and retry |
| **Timeout, dropped connection, an answer that does not settle the payment, a transaction ID that already exists** | `*payments.ProviderError`, **`OutcomeUnknown == true`** — the payment may have gone through. Recover by asking (`Reconcile`, or a status lookup on your own reference), never by repeating |
| A webhook did not authenticate | `*payments.WebhookVerificationError`; `Reason` names which component failed |
| An operation the provider does not declare | `*payments.UnsupportedCapabilityError` |
| A Bankart card decline arriving as `returnType: ERROR` on the low-level client | returned as a `bankart.TransactionResponse` — a business outcome, not an error. Through the SPI the same decline is a `*payments.DeclinedError` |

Everything above matches `payments.ErrPayment` with `errors.Is`, so one check covers the lot; `errors.As` reaches
the concrete type. Each adapter's own client stays public below the SPI with its own richer errors, all matching
that adapter's sentinel (`bankart.ErrBankart`): `*bankart.APIError` (the gateway refused the call, or its
answer leaves the outcome open, which sets `OutcomeUnknown`; it carries `ErrorCode`, `HTTPStatus` and the raw body),
`*bankart.TransportError` (no verdict was received),
`*bankart.TransactionFailedError`, `*bankart.SignatureError`, `*bankart.NotificationError`. Reaching for the
client means accepting those too.

```go
// classify says what to do about an error from the SPI.
func classify(err error) string {
	var declined *payments.DeclinedError
	var provider *payments.ProviderError
	var unsupported *payments.UnsupportedCapabilityError
	var unverified *payments.WebhookVerificationError
	switch {
	case err == nil:
		return "ok"
	case errors.As(err, &declined):
		return "declined, tell the buyer (code " + declined.DeclineCode + ")"
	case errors.As(err, &provider) && provider.OutcomeUnknown:
		return "outcome unknown: ask, never repeat"
	case errors.As(err, &provider):
		return "rejected (code " + provider.Code + "): safe to correct and retry"
	case errors.As(err, &unsupported):
		return "unsupported: " + string(unsupported.Capability)
	case errors.As(err, &unverified):
		return "not authenticated: " + unverified.Reason
	case errors.Is(err, payments.ErrPayment):
		return "some other payment failure"
	}
	return "not a payment failure"
}
```

Below the SPI, the same distinction reads like this: a declined card is an outcome on the response, and what
returns an error is everything the caller got wrong or cannot proceed past.

```go
// debitAndReport shows the Client below the SPI, where a declined card is an outcome and not an error.
func debitAndReport(ctx context.Context, client *bankart.Client) (string, error) {
	amount, err := payments.ParseDecimal("9.99")
	if err != nil {
		return "", err
	}
	request, err := bankart.NewPaymentRequestBuilder("order-2026-0003", amount, "EUR").
		RedirectURLs("https://shop.example/checkout/success",
			"https://shop.example/checkout/cancel",
			"https://shop.example/checkout/error",
			"https://shop.example/payments/bankart/callback").
		Build()
	if err != nil {
		return "", err
	}

	response, err := client.Debit(ctx, request)
	var api *bankart.APIError
	var transport *bankart.TransportError
	switch {
	case errors.As(err, &transport), errors.As(err, &api) && api.OutcomeUnknown:
		return "outcome unknown: look it up by merchant transaction id", nil
	case errors.As(err, &api):
		return fmt.Sprintf("rejected, HTTP %d, code %d", api.HTTPStatus, api.ErrorCode), nil
	case err != nil:
		return "", err
	case response.ReturnType == bankart.ReturnError:
		// A business outcome (a declined card, say), not a failed call. Branch on the codes in response.Errors.
		first := response.Errors[0]
		return fmt.Sprintf("declined with %d", first.ErrorCode), nil
	case !response.Success:
		return "outcome unknown: look it up by merchant transaction id", nil
	}
	return "started " + response.UUID, nil
}
```

A constructor or builder that refuses its input returns an error matching `payments.ErrInvalidArgument` that
names the field. Struct literals bypass constructors, so every request and intent also has `Validate()`, and the
client and the adapter call it before anything is sent.

Branch on codes, never on messages. Bankart reserves the right to reword message text.

## Quickstart — Bankart

Every Go block in this README is lifted from the `example_test.go` files of `payments/bankart` and
`payments/paymentstest`: `go vet` compiles them, and `go test` runs the ones that need no network or credentials and
checks their output. The ones that do are compiled and not run. Credentials in them are placeholders.

```go
// newProvider builds Bankart as a payments.Provider on the prod connector. Build it once and share it.
func newProvider() (*bankart.PaymentProvider, error) {
	config, err := bankart.ProductionConfig("test-api-key", "my-api-user", "my-api-password", "test-shared-secret")
	if err != nil {
		return nil, err
	}
	client, err := bankart.NewClient(config)
	if err != nil {
		return nil, err
	}
	verifier, err := bankart.NewNotificationVerifier(config.SharedSecret)
	if err != nil {
		return nil, err
	}
	return bankart.NewPaymentProvider(client, verifier)
}
```

That is the prod connector. To try things out against the sim connector instead, see `payments/bankart/sim`: its
environment variables are `BANKART_SIM_*`, it refuses to run in CI or with a connector whose name does not end in
`Sim`, and `go run ./payments/bankart/sim/cmd/simrun` (from `golang/`, by hand) prints what it needs.

A one-off hosted checkout, where `orderStore` is whatever persists your orders:

```go
// orderStore is whatever persists the consumer's orders.
type orderStore interface {
	MarkAwaitingPayment(orderRef, checkoutRef string) error
}

// beginCheckout starts a one-off hosted checkout and returns where to send the buyer.
func beginCheckout(provider payments.Provider, orders orderStore, orderRef string) (string, error) {
	amount, err := payments.MoneyOf("9.99", "EUR")
	if err != nil {
		return "", err
	}
	intent, err := payments.NewIntentBuilder(orderRef).
		Amount(amount).
		Description("Example Product").
		URLs("https://shop.example/checkout/success",
			"https://shop.example/checkout/cancel",
			"https://shop.example/checkout/error",
			"https://shop.example/payments/bankart/callback").
		Build()
	if err != nil {
		return "", err
	}
	target, err := provider.StartCheckout(intent)
	if err != nil {
		return "", err
	}
	// Persist this BEFORE redirecting. The webhook that decides whether the payment happened arrives
	// independently of the buyer's browser, and may well arrive first.
	if err := orders.MarkAwaitingPayment(orderRef, target.CheckoutRef); err != nil {
		return "", err
	}
	return target.RedirectURL, nil
}
```

and a handler around it:

```go
// checkoutHandler is an HTTP handler around beginCheckout.
func checkoutHandler(provider payments.Provider, orders orderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		redirectURL, err := beginCheckout(provider, orders, r.PathValue("order"))
		if err != nil {
			http.Error(w, "the payment could not be started", http.StatusBadGateway)
			return
		}
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	}
}
```

A recurring one differs only in the intent:

```go
// beginSubscription starts a recurring hosted checkout: a monthly charge, first taken on the day of the checkout.
func beginSubscription(provider payments.Provider, orders orderStore, orderRef string) (string, error) {
	amount, err := payments.MoneyOf("9.99", "EUR")
	if err != nil {
		return "", err
	}
	intent, err := payments.NewIntentBuilder(orderRef).
		Amount(amount).
		Recurrence(payments.Monthly()).
		Description("Example Product, monthly").
		URLs("https://shop.example/checkout/success",
			"https://shop.example/checkout/cancel",
			"https://shop.example/checkout/error",
			"https://shop.example/payments/bankart/callback").
		Build()
	if err != nil {
		return "", err
	}
	target, err := provider.StartCheckout(intent)
	if err != nil {
		return "", err
	}
	if err := orders.MarkAwaitingPayment(orderRef, target.CheckoutRef); err != nil {
		return "", err
	}
	return target.RedirectURL, nil
}
```

Bankart has no plan catalogue and no trial, so a recurring intent has to carry its own `Amount` and a
`payments.Recurrence` (`payments.Monthly()`, `payments.Yearly()` or `payments.Every(n, unit)`); a `PlanRef` alone,
or a recurrence with trial days, is refused by name rather than quietly sold as something else.

**The synchronous answer is not the outcome.** For any redirect flow the gateway's immediate response only
says the transaction started; the documentation is explicit that *"for the final result you should only
trust the notification, NOT the back redirection."* A buyer who lands on your success URL has not
necessarily paid.

`bankart.Client` remains available underneath for everything the SPI does not cover — preauthorize, capture,
void, payout, register/deregister, incremental authorization, the schedule API, the options request, and
the status lookups.

**Status lookups are rate-limited to 5 requests per minute per transaction** (per `transactionUuid` or
`merchantTransactionId`), answered with HTTP 429 beyond that. Do not poll faster.

## Handling a webhook

The same code serves any provider behind the SPI.

```go
// ledger is whatever durably records the consumer's payment events.
type ledger interface {
	Record(event payments.Event) error
}

// webhookHandler serves any provider behind the SPI.
func webhookHandler(provider payments.Provider, events ledger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The RAW bytes, exactly as received. Never decode and re-encode them first.
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "unreadable body", http.StatusBadRequest)
			return
		}
		headers := make(map[string]string, len(r.Header))
		for name := range r.Header {
			headers[name] = r.Header.Get(name)
		}
		// RequestURI is the path plus the query string, as the gateway called it.
		webhook, err := payments.PostWebhook(body, r.URL.RequestURI(), headers)
		if err != nil {
			http.Error(w, "unusable request", http.StatusBadRequest)
			return
		}

		event, err := provider.HandleWebhook(webhook)
		var unverified *payments.WebhookVerificationError
		if errors.As(err, &unverified) {
			// Not authenticated: change nothing, answer non-2xx.
			http.Error(w, "not authenticated", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "could not be handled", http.StatusInternalServerError)
			return
		}

		// Persist FIRST, acknowledge SECOND. Acknowledging before the state is durable turns a crash into a
		// payment you will never hear about again.
		if err := events.Record(event); err != nil {
			http.Error(w, "could not be recorded", http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, payments.Acknowledgement(event))
	}
}
```

**The body must be the raw bytes as received.** Every signature scheme here covers the exact octets the
provider transmitted, so a body that has been parsed and re-serialised will not verify however identical it
looks — in Go that means `io.ReadAll(r.Body)`, not a `json.Decoder` and not a middleware that reads or rewrites
the body before you do. This is the single most common way a working integration is reported as broken.

**The request URI includes the query string.** Bankart signs the path and query of the `callbackUrl` it was given
(`/callback?order=1`, not `/callback`), and `r.URL.RequestURI()` is exactly that. Behind a proxy that rewrites the
path, pass the URI as the gateway called it.

A `*payments.WebhookVerificationError` means the request did not authenticate. Return a non-2xx and change
nothing: an unverifiable webhook is indistinguishable from an attacker asserting that a payment succeeded.

What the ledger's `Record` does with the event is yours. A type switch over the closed family:

```go
// apply is the consumer's own handling of one event: a type switch over the closed family. Go cannot enforce an
// exhaustive switch, so keep a default for the day a new event appears.
func apply(event payments.Event) string {
	switch e := event.(type) {
	case payments.PaymentSucceeded:
		if subscription, ok := e.Subscription(); ok {
			return "a cycle of " + subscription + " was paid"
		}
		return "order " + e.MerchantReference + " was paid"
	case payments.PaymentFailed:
		return "an attempt failed with " + e.DeclineCode + ": keep access, a retry may follow"
	case payments.CheckoutCompleted:
		return "checkout " + e.CheckoutRef + " completed"
	case payments.SubscriptionCreated:
		return "subscription " + e.SubscriptionRef + " started"
	case payments.SubscriptionRenewed:
		return "subscription " + e.SubscriptionRef + " is paid until " + e.CurrentPeriodEnd.Format(time.DateOnly)
	case payments.SubscriptionCancelled:
		if e.EndsAtPeriodEnd() {
			return "access is owed until " + e.EffectiveAt.Format(time.DateOnly)
		}
		return "access ends now"
	case payments.DunningExhausted:
		return "retries are over: revoke access"
	case payments.Refunded:
		return "refund " + e.RefundRef + " recorded"
	case payments.UnknownEvent:
		// Verified but not modelled: keep the raw payload, it is an audit fact.
		return "kept " + e.Header.RawPayload
	default:
		// SubscriptionPlanChanged, SubscriptionExpired, TrialStarted, TrialEnding, ChargebackOpened,
		// ChargebackReversed: record them, they are facts.
		return fmt.Sprintf("recorded %T", e)
	}
}
```

## Testing against this SPI

`payments/paymentstest` ships in the module as an ordinary package — not a `_test.go` file, because a double that
lives in a test file is one that nobody else can import, and the alternative is a hand-rolled fake that quietly
returns what no real adapter could. `paymentstest.Recording` is the virtual connector: a `payments.Provider`
that answers what a test told it to, and remembers what it was asked.

```go
// begin is the consumer's code under test: it starts a checkout and says what became of it.
func begin(provider payments.Provider, orderRef string) (string, error) {
	amount, err := payments.MoneyOf("9.99", "EUR")
	if err != nil {
		return "", err
	}
	intent, err := payments.NewIntentBuilder(orderRef).
		Amount(amount).
		URLs("https://shop.example/ok", "https://shop.example/cancel", "https://shop.example/error", "https://shop.example/callback").
		Build()
	if err != nil {
		return "", err
	}
	target, err := provider.StartCheckout(intent)
	if err != nil {
		var failed *payments.ProviderError
		if errors.As(err, &failed) && failed.OutcomeUnknown {
			return "", fmt.Errorf("do not retry %s, ask the provider first: %w", orderRef, err)
		}
		return "", err
	}
	return target.RedirectURL, nil
}
```

Scripted answers come back in order; a scripted error is returned rather than a result; and an **unscripted call
returns an error** matching `payments.ErrNothingScripted`, naming the method and what to script. A double that
quietly returns a zero value is how a test passes for a reason nobody intended.

```go
func ExampleRecording() {
	target, err := payments.RedirectTargetOf("https://pay.example/abc", "chk_abc")
	if err != nil {
		fmt.Println(err)
		return
	}

	// The virtual connector: it answers in order, and a scripted error is returned rather than a result.
	virtual := paymentstest.NewRecording().
		WillReturnCheckout(target).
		WillFailCheckout(&payments.ProviderError{Message: "timed out", Provider: paymentstest.DefaultID, OutcomeUnknown: true})

	redirectURL, err := begin(virtual, "order-1")
	fmt.Println(redirectURL, err)

	_, err = begin(virtual, "order-2")
	fmt.Println(err)

	// Nothing is left in the script, so a third call is an error naming what to script, never a quiet zero value.
	_, err = begin(virtual, "order-3")
	fmt.Println(errors.Is(err, payments.ErrNothingScripted))

	// The call log: every intent the code under test sent.
	last, _ := virtual.LastCheckout()
	fmt.Println(len(virtual.Checkouts()), last.MerchantReference, virtual.ScriptExhausted())
	// Output:
	// https://pay.example/abc <nil>
	// do not retry order-2, ask the provider first: timed out
	// true
	// 3 order-3 true
}
```

**Capability gating.** `paymentstest.NewBuilder().Without(...)` declares everything but what it names, so you can
prove your code copes with a provider that cannot refund; `.Capabilities(...)` declares exactly what it names. A
refused call is not logged, because nothing was asked of the provider.

```go
func ExampleBuilder_Without() {
	// A provider that cannot refund: the shape of "prove my code copes with one".
	virtual := paymentstest.NewBuilder().
		ID("virtual").
		Without(payments.CapabilityRefund).
		Build()

	fmt.Println(virtual.ID(), payments.Supports(virtual, payments.CapabilityRefund))

	request, err := payments.FullRefund("pay-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = virtual.Refund(request)
	var unsupported *payments.UnsupportedCapabilityError
	fmt.Println(errors.As(err, &unsupported), unsupported.Capability)
	fmt.Println(err)

	// A refused call was never asked of the provider, so it is not logged.
	fmt.Println(len(virtual.Refunds()))
	// Output:
	// virtual false
	// true REFUND
	// Provider "virtual" does not support REFUND
	// 0
}
```

**The call log.** `Checkouts()`, `Webhooks()`, `Reconciles()`, `Cancellations()` and `Refunds()` return copies of
everything the double was asked, in order; `LastCheckout()` and `LastRefund()` return an error wrapping
`paymentstest.ErrNotCalled` rather than a zero value; `ScriptExhausted()` is what a test asserts at the end; and
`ResetCalls()` forgets the log but keeps the script. Every event has a builder, so a suite can script any of them:

```go
func ExampleRecording_WillReturnEvent() {
	// Every event has a builder, so a suite can construct any of them.
	header, err := payments.NewHeaderBuilder("evt-1", paymentstest.DefaultID, time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)).
		Acknowledgement("OK").
		Build()
	if err != nil {
		fmt.Println(err)
		return
	}
	succeeded, err := payments.NewPaymentSucceededBuilder(header, "pay-1").MerchantReference("order-1").Build()
	if err != nil {
		fmt.Println(err)
		return
	}

	virtual := paymentstest.NewRecording().
		WillReturnEvent(succeeded).
		WillFailWebhook(&payments.WebhookVerificationError{Message: "bad signature", Provider: paymentstest.DefaultID, Reason: "signature-mismatch"})

	webhook, err := payments.PostWebhook([]byte(`{"ok":true}`), "/payments/callback", map[string]string{"X-Signature": "my-signature"})
	if err != nil {
		fmt.Println(err)
		return
	}

	event, err := virtual.HandleWebhook(webhook)
	fmt.Printf("%T %q %v\n", event, payments.Acknowledgement(event), err)

	_, err = virtual.HandleWebhook(webhook)
	var unverified *payments.WebhookVerificationError
	fmt.Println(errors.As(err, &unverified), unverified.Reason)

	// The call log keeps the webhook as it was received.
	fmt.Println(len(virtual.Webhooks()), virtual.Webhooks()[0].RequestURI())
	// Output:
	// payments.PaymentSucceeded "OK" <nil>
	// true signature-mismatch
	// 2 /payments/callback
}
```

The double does not re-validate what it is handed, and verifies no webhook — script a
`*payments.WebhookVerificationError` to exercise that path. It is safe for concurrent use.

## Signature verification

**Bankart** — HMAC-SHA512 over five components joined by a single `\n`, Base64 of the raw MAC bytes:

```
POST
sha512hex(request body, exactly as transmitted)
application/json; charset=utf-8
Tue, 14 Jul 2026 13:15:03 GMT
/api/v3/transaction/yourApiKey/debit
```

The `X-Signature` header carries the **bare Base64 value**, with no `Gateway KEY:` prefix. The inner body
hash is hex; the outer HMAC is binary → Base64 and *not* hex, which is the step both vendors' docs
specifically warn about. Outbound, the client sends `Date` and `X-Date` with the same value, because the
docs give `X-Date` precedence and something in transit may rewrite `Date`. Inbound, the verifier recomputes
in constant time (`hmac.Equal`) and rejects a `Date` more than 60 seconds from now.

If a signature is being rejected, `signing.Signer.CanonicalMessage(...)` returns the exact string being hashed.
Compare that, not the signature. The documentation prints `UTC` where the `Date` header should say `GMT`; that is
immaterial, because the signature covers whatever string the header holds. The example below signs a synthetic vector
by the rule the documentation's own example established (compact body, substituted API key):

```go
// signatureExampleBody is a synthetic compact body: the bytes sent are the bytes hashed, never a pretty-printed form.
const signatureExampleBody = `{"merchantTransactionId":"2026-03-14-0004","amount":"9.99","currency":"EUR"}`

func Example_signing() {
	signer, err := signing.NewSigner("test-shared-secret")
	if err != nil {
		fmt.Println(err)
		return
	}
	const contentType = "application/json; charset=utf-8"
	const date = "Tue, 14 Jul 2026 13:15:03 UTC"
	// The URI carries the substituted API key, not the literal {apiKey} the docs print.
	const requestURI = "/api/v3/transaction/test-api-key/debit"

	fmt.Println(signer.CanonicalMessage("POST", []byte(signatureExampleBody), contentType, date, requestURI))
	fmt.Println(signer.Sign("POST", []byte(signatureExampleBody), contentType, date, requestURI))
	// Output:
	// POST
	// 8241e01c5b80029b…e701fc725e (the SHA-512 of the body, 128 hex characters)
	// application/json; charset=utf-8
	// Tue, 14 Jul 2026 13:15:03 UTC
	// /api/v3/transaction/test-api-key/debit
	// 371r15wpmtBTWoZ9M7R+IfeKf/SKY31zjHlq6iWDdcFWx9qy665zJVi6bJT3wgCrVGyr0YXjGFqzpftOCakkHw==
}
```

The SPI does all of this for you in `HandleWebhook`. Below it, `bankart.NotificationVerifier` takes the components
out of the request you received:

```go
func ExampleNotificationVerifier_VerifyAndParse() {
	// A fixed clock, so that the callback is inside the verifier's 60 second window whenever this runs.
	now := time.Date(2026, 7, 14, 13, 15, 3, 0, time.UTC)
	verifier, err := bankart.NewNotificationVerifierWith("test-shared-secret", signing.SHA512, bankart.DefaultMaxSkew,
		bankart.FixedClock(now))
	if err != nil {
		fmt.Println(err)
		return
	}

	// In production these five components, and the X-Signature value, come out of the request you received.
	// Here a Signer plays the gateway.
	body := []byte(`{"result":"OK","uuid":"7f3c91e2a4d05b8e6c15","merchantTransactionId":"order-2026-0001",` +
		`"transactionType":"DEBIT","amount":"9.99","currency":"EUR"}`)
	const contentType = "application/json; charset=utf-8"
	const requestURI = "/payments/bankart/callback?order=1"
	date := signing.FormatDate(now)
	gateway, _ := signing.NewSigner("test-shared-secret")
	presented := gateway.Sign("POST", body, contentType, date, requestURI)

	signed, err := signing.NewSignedRequest("POST", body, contentType, date, requestURI)
	if err != nil {
		fmt.Println(err)
		return
	}
	notification, err := verifier.VerifyAndParse(signed, presented)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(notification.TransactionType, notification.Result, notification.Amount, notification.Currency)

	// A callback that arrives too late (or too early) is refused before its signature is even compared.
	stale, _ := bankart.NewNotificationVerifierWith("test-shared-secret", signing.SHA512, bankart.DefaultMaxSkew,
		bankart.FixedClock(now.Add(5*time.Minute)))
	_, err = stale.VerifyAndParse(signed, presented)
	var rejected *bankart.SignatureError
	fmt.Println(errors.As(err, &rejected), errors.Is(err, bankart.ErrBankart))
	// Output:
	// DEBIT OK 9.99 EUR
	// true true
}
```

## Open questions — Bankart

Where the published documentation is silent or contradicts itself, this library takes the defensive reading
and records why. A run against the Bankart sim connector (Bankart's portal calls it a "Sim connector") settles these and
nothing else does. The sim connector is for test environments and for actually trying things out. **A run on
2026-10-28 settled questions 1–6**, and each says so below; 7–10 and the refund question at the end are still
read from documents alone.

**1. Notifications are JSON, not XML — settled, observed.** The integration guide says the gateway "sends a
notification XML to the callback URL", and the same guide writes
`referenceTransactionId (XML) / referenceUuid (JSON)`, wording that survives from the older API. Every callback
the Bankart sim connector sent was JSON with `Content-Type: application/json; charset=utf-8`. This library parses JSON.

**2. The documented signature example does not reproduce as printed — settled, observed.** Both points were
confirmed by reproducing the gateway's own published signature independently, both are pinned in
the signing tests against a synthetic vector computed the same way (`testdata/bankart/signing-vectors.json`), and the
gateway accepted requests signed this way:

- The body that is hashed is the **compact** JSON actually transmitted. The docs display their example body
  pretty-printed, but the SHA-512 they publish is of the compact form.
- The signed URI carries the **substituted** API key. The docs' concatenation block prints
  `/api/v3/transaction/{apiKey}/debit`, yet their published signature only reproduces from
  the URI with the API key substituted.

**3. The `X-Signature` format was a real discrepancy, and it is settled.** Some pages describe the value as
`Gateway API_KEY:BASE64_SIGNATURE`; the v3 pages describe a bare signature. The OpenAPI specification does
not mention signatures at all — its only security scheme is Basic Auth — so it cannot arbitrate. The prose
documentation's worked example uses the bare form and *reproduces*, so that is what this library sends and
verifies, pinned by a test naming the source. The gateway accepted it, and signs its own callbacks the same way.

**4. A notification's signature — settled, observed.** The docs say notifications are signed "the same as
described in Signature" with values taken from the request received, and stop there. Every callback the Bankart
sim connector sent carried:

- the signature in **`X-Signature`**, bare Base64;
- a signature over the **path and query string** of the `callbackUrl` — `/callback?order=1`, not `/callback`;
- a **SHA-512** body digest;
- `X-Date` and `Date`, with the same value.

Pass `NotificationVerifier` the path and query exactly as received; with that, it accepted every callback as
delivered. *"When no signature is sent with the request, the payload will be hashed using MD5"* describes the
unsigned case. **A missing signature is never accepted**, and `signing.MD5` is retained only for a deployment
observed to sign that way, which this one does not.

**5. GET signing — settled, observed.** The docs describe signing only for the transaction API's POSTs. The
status API's GETs are signed here with the hash of an empty body and a `Content-Type` sent alongside, and the
gateway accepted them. An **unsigned** status lookup was refused, with `errorCode` 1004 "Invalid Date header"
and HTTP 500, so on a connector with request signing enabled every call is signed, lookups included.

**6. `Content-Type` case — settled, observed.** The docs' example signs `application/json; charset=utf-8` in
lower case, which is what this client sends and signs, and what the gateway accepted. A raw-socket probe
confirmed that the Java client transmitted it byte-for-byte as set; Go's `net/http` writes header values as given.

**7. Inconsistent field shapes across the docs' own examples**, all handled:

| Field | Variation |
|---|---|
| `returnData` | Flat with `_TYPE` in notifications; nested under `creditcardData` in the status API |
| `transactionType` | `"debit"` in one status example, `"DEBIT"` elsewhere — matched case-insensitively |
| `code` (notification) | Typed as a number, sent as the string `"2016"` in the example; the Bankart sim connector sent a JSON number. Both parse |
| Notification error fields | `message`/`code` in the prose and every example; `errorMessage`/`errorCode` in the OpenAPI `Callback` schema. The Bankart sim connector sent `message`/`code`; both spellings are read |
| `amount` | A JSON string in most examples, a JSON number in the chargeback example |
| Status errors | Named `message`/`code`, not `errorMessage`/`errorCode` as in transaction errors |
| `ScheduleStatus` | The `start` endpoint's own example sends `NON-EXISTING`, a value the enum does not declare |
| `ScheduleResponse` | Declares `additionalProperties: false`, yet every error example carries `errorMessage`/`errorCode`, which it does not declare |
| `OptionsResponse.options` | Declared as an array of `{key,value}`; the endpoint's own example returns a map |
| `PayByLinkData` | The OpenAPI schema says `{payByLink, sendViaEmail}`; the prose docs' table and example say `{expiresAt, cancelUrl}`. The prose version is modelled — the schema looks stale |

**8. Bankart has no subscription webhook of its own.** `TransactionType` has no `SCHEDULE` value: a
recurring charge arrives as an ordinary transaction callback carrying a populated `scheduleData`, and there
is no discriminator separating "schedule paused" from "schedule cancelled" from "renewal failed". The
adapter maps what the payload allows and leaves the rest to `Reconcile`, which reads the schedule directly.

**9. A pay-by-link cancel endpoint exists but is undocumented.** The prose docs show `cancelUrl` values
pointing at `/api/v3/payByLink/{id}/cancel`, a route absent from the OpenAPI specification's paths
entirely. Its verb and request shape are unknown, so nothing here calls it.

**10. What the gateway answers when it fails itself is undocumented.** The published material names no status of 500 or
above and no list of general error codes; the one such answer observed is 1004 under HTTP 500 (question 5). This library
takes the defensive reading: under HTTP 500 and above only a stated result or a code known to refuse the request is a
verdict, under any other status an answer has to state something too, and the rest is an unknown outcome, or a refusal
under a 4xx.
[docs/bankart.md](docs/bankart.md) has the rule and the codes.

**Still open: a successful refund on the Bankart sim connector, and whether its callback carries
`referenceUuid`.** Refunds are disabled on the Bankart sim connector (below), so none has succeeded. The callback
for the refused refund carried no `referenceUuid` or `referenceTransactionId`, and a successful refund's callback has
not been seen. [docs/sim-connector.md](docs/sim-connector.md) lists the run that re-tries the refund once refunds are
enabled there. Until then, link a refund callback to its debit by your own records, or with `StatusByUUID`.

### What a connector decides

The 2026-10-28 run also showed that some things the API documents as available are switched on or off per
connector, as the bank's contract says. Each refusal below arrived as a transaction error in `errors`, not as a
general error, and none is a library fault:

- **Currencies.** The Bankart sim connector refused EUR (`3002` "Currency is not available for this connector") and
  accepted MKD at 2 decimals.
- **Transaction types.** It refused a refund (`3002` "Transaction Type refund is disabled for this connector").
  Ask Bankart to enable every type your contract covers, on the sim connector as well as on the prod connector. Refunds
  are the one still outstanding on the Bankart sim connector.
- **3-D Secure customer data.** It refused a debit without `customer.billingAddress1`, `billingCity`,
  `billingCountry`, `billingPostcode` and `email` (`1002`). These are the EMV 3-D Secure fields Bankart's
  merchant onboarding guide lists in its section 3.4. Send them on every debit.


## Building

```bash
cd golang
gofmt -l .                                              # prints nothing
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
./coverage.sh                                           # go test -race with a 90% floor per package
go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
```

For Java, in `java/` with `JAVA_HOME` at JDK 25: `./mvnw -B verify` builds the whole reactor, runs the tests and
enforces JaCoCo at 90% line and 80% branch per module, and `./mvnw spotless:apply` formats. `./gate.sh` runs every
check for both languages.

Requires Go 1.27. The two tools are run with a pinned version and are not dependencies of the module. The race
detector needs a C toolchain: `coverage.sh` says so and runs without it where there is none, and `./gate.sh` refuses
to run without one.
No test reaches a live gateway: the Go tests use an `httptest` gateway and the Java tests a WireMock stub on loopback,
and the tests of the sim tooling in both languages use loopback listeners.

## Documentation

- [docs/](docs/): the SPI, the Bankart adapter, the two languages' parity, the build and release, the sim connector
  runs, and what is planned or was decided against
- Bankart [API Reference V3](https://gateway.bankart.si/documentation/apiv3) and
  [integration guide](https://gateway.bankart.si/documentation/gateway)
- Bankart [OpenAPI specification](https://gateway.bankart.si/Schema/V3/OpenApiSpecification.yml)

## License

Apache License 2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE).
