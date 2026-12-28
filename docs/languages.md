# Go and Java: parity and divergences

The library is two implementations of one contract, both maintained. A behaviour change lands in both on one branch,
proven by the shared fixtures in `testdata/`. This document records how the Go module and the Java reactor line up,
the places where they differ on purpose, and the rules the Go module keeps.

## Layout

```
java/        pom.xml (parent `payments`), payments-core, payments-bankart, mvnw
golang/      go.mod (github.com/blagojsk/payments/golang), coverage.sh, internal/, payments/
testdata/    bankart/fixtures/*.json, bankart/signing-vectors.json, bankart/parity.json   (shared, root)
```

The Go packages mirror the Java modules:

| Go package | Java counterpart | Holds |
|---|---|---|
| `payments` | `payments-core`: `payments`, `event`, `exception` | the `Provider` interface, `Money`, `Decimal`, intents, refunds, snapshots, webhooks, the 15 events, the refusals |
| `payments/paymentstest` | `payments-core`: `testing` | the recording double (the virtual connector's test side) |
| `payments/bankart` | `payments-bankart`: root, `model`, `notification`, `exception`, `internal.Codec` | `Client`, `Config`, the request and response models, `NotificationVerifier`, `ParseNotification`, `PaymentProvider` |
| `payments/bankart/signing` | `payments-bankart`: `signing` | `Signer`, `SignedRequest`, `BodyDigest` |
| `payments/bankart/sim` | the sim connector harness in test sources | `Environment`, `CallbackRecorder`, `Run`; entry point `sim/cmd/simrun` |
| `payments/bankart/internal/jsonx` | `internal.Json` | the strict JSON reader and writer |
| `internal/fixtures` | `Fixtures` | the shared test-data loader |

Java's `model`, `notification` and `exception` sub-packages are flattened into Go's `bankart`: they refer to each other
heavily, Go has no cyclic imports, and one package of cohesive names is what Go SDKs do. `signing` stays separate
because it depends on nothing in the model. The Java side keeps what only it has: the `payments-core` /
`payments-bankart` split (Go has one module), the `Provisional` annotation, and the Maven coordinates.

## Rules both keep

- **No runtime dependency.** Go: `go.mod` lists no `require`; tests use the standard `testing` and `net/http/httptest`,
  with no assertion library, and `go list -m all` lists the module itself and nothing else. The gate's tools
  (`staticcheck`, `govulncheck`) are pinned to an exact version and run with `go run <path>@<version>`, never as a
  module dependency, so an unpinned linter cannot turn a green line red on a day nobody touched it. Java: neither
  module has a runtime dependency; see [build-and-release.md](build-and-release.md).
- **The hand-written JSON reader and writer** exist in both, for the same reasons: `encoding/json` offers neither
  document-order keys, nor exact decimals that keep their scale, nor a depth cap, nor errors that name the offset. The
  signed body is exactly the bytes the writer produced, so the writer's field order is part of the contract.
- **Shared test data.** The recorded Bankart payloads, the signing vector and the parity cases live under the root
  `testdata/` and are read by every Go and Java test that needs them. A shared case where the two languages word a
  refusal differently asserts the kind and the field named, never the sentence; a signature in a shared case is
  computed by a tool independent of both suites (the file's `_comment` names it). Only what a JSON file cannot express
  (a value a Java enum cannot hold, a `null` argument) stays language-local. One language changing a case in
  `parity.json` without the other fails the suite of the one that no longer matches.
- **Assert the wire, never a round trip.** A Java test reads the request WireMock recorded (path, headers, exact body,
  recomputed signature) with Jackson as an independent reader; a Go test does the same against `httptest`.
- **Constant-time comparison.** `signing.Signer.Verify` compares with `hmac.Equal` (Java:
  `MessageDigest.isEqual`) and the notification verifier never accepts a missing signature. The timing itself is not
  observable in a unit test, so the rule is held by the refusal tests (tampered body, missing and foreign signature,
  `Date` outside the window) and by a review check for `==` or `equals` on a signature.
- **No test reaches a live host.** The sim connector run is manual only ([sim-connector.md](sim-connector.md)); the Go
  tooling (`payments/bankart/sim`) reads its credentials from the environment only (`BANKART_SIM_*`), refuses a
  connector whose name does not end in "Sim", and prints no secret. It refuses before any request is built.
- **Coverage floors only go up.** Go: 90% statement coverage per package, checked by `golang/coverage.sh`, which runs
  `go test -count=1 -race -cover -coverprofile` (a cached result cannot hide a regression), fails when any package is
  below the floor or when it checked no package at all, and excludes `sim/cmd/` by path because it is wiring only. It
  runs without the race detector, and says so, where there is no C toolchain. Java: 90% line and 80% branch per module.
- **Refusals are typed and name their field.** In Go a constructor, builder or `Validate()` that refuses its input
  returns an error matching `payments.ErrInvalidArgument`; everything an adapter raises at the SPI boundary matches
  `payments.ErrPayment`, and every Bankart-shaped failure `bankart.ErrBankart`. `errors.As` reaches the concrete type
  (`*payments.DeclinedError`, `*payments.ProviderError`, `*payments.WebhookVerificationError`, `*bankart.APIError`,
  `*bankart.TransportError`, `*bankart.TransactionFailedError`) holding the code, status or outcome flag. A request to
  the gateway that produces no verdict (a transport failure, or an answer that settles nothing), or a checkout or
  refund that names a duplicate transaction, makes `bankart.PaymentProvider` return a `*payments.ProviderError` with
  `OutcomeUnknown` true, and nothing else sets it.
- **The signature** is HMAC-SHA512 over `METHOD`, the hex SHA-512 of the body, `Content-Type`, `Date` and the request
  URI, joined by bare newlines, Base64 of the raw MAC, with the API key substituted in the URI. A tampered body fails
  verification with a `*bankart.SignatureError` and nothing is parsed. See [bankart.md](bankart.md).
- **Formatting and encoding.** `gofmt -l` (the module's own toolchain's) prints nothing, then `go vet`, `staticcheck`,
  the coverage script and `govulncheck`. `.gitattributes` marks `*.go`, `go.mod`, `go.sum` and `*.sh` as `text eol=lf`
  so `gofmt` is clean on Windows checkouts.

## Where Go is stricter than Java was, now adopted by Java

Porting to Go found six places where Go refused more than Java did. Java adopted each, with a Java test that fails
without it and, where a JSON file can state the case, a case in `testdata/bankart/parity.json` that both suites assert.
None weakens a refusal.

| # | Behaviour | Java's adoption |
|---|---|---|
| 1 | A webhook that verifies but whose body is not a valid notification is a `*payments.ProviderError` | `BankartPaymentProvider.handleWebhook` catches `BankartNotificationException` after verification and raises `PaymentProviderException` (outcome known), cause kept, so nothing but a `PaymentException` leaves the SPI. Shared cases: `this is not json`, an empty body, `[1, 2]` and `{"result":"OK","uuid":"u-1","customer":"nobody"}`, each correctly signed |
| 2 | An unknown `payments.PeriodUnit` is refused by name rather than billed as a year | Structural, no code: Java's `PeriodUnit` is a closed enum. A test pins that every constant maps to a `SchedulePeriodUnit`, so a constant added later cannot fall into a default. No shared case, since JSON cannot carry a value a Java enum cannot hold |
| 3 | A schedule whose period unit is empty or `UNKNOWN` is refused at validation; a schedule change's wire type omits an absent or `UNKNOWN` unit | The `Schedule` compact constructor (so `Schedule.every` too) refuses `UNKNOWN`, naming `periodUnit`; null stays a `NullPointerException`. `StartScheduleRequest` and `UpdateScheduleRequest` keep their optional unit and the codec omits `periodUnit` when it is absent or `UNKNOWN`, so `UNKNOWN` is never on the wire. Reading a response keeps `UNKNOWN` as the lenient reader's value. Shared cases: the unit absent and `UNKNOWN`, both refused, and a start and an update request whose recorded body has no `periodUnit` key |
| 4 | `RedirectResult` refuses a blank redirect URL | `RedirectResult` refuses blank (`IllegalArgumentException` naming `redirectUrl`); null stays a `NullPointerException`. The check also goes into `BankartClient.toRedirect`, so `startCheckout` and `startRegistration` raise `PaymentProviderException` and the `IllegalArgumentException` never leaves the adapter. Shared cases: `""` and `"   "`, asserted at the provider (a `REDIRECT` response with that `redirectUrl` through `startCheckout`) |
| 5 | A webhook currency that is not an ISO code drops the amount instead of failing `HandleWebhook` | The event mapping builds the `Money` through a helper that returns no amount for a currency `Money` refuses; the event is still produced. Shared case: a verified `DEBIT` webhook with `"amount":"9.99"` and `"currency":"eur"` |
| 6 | The sim tooling listens on `127.0.0.1` only, takes its environment through an injected lookup, and returns exit codes | `CallbackRecorder` binds `127.0.0.1`; `SimConnectorRun` takes an environment lookup and the two streams and returns an exit code, `main` only wires them. Java tests only; the sim is manual, so there is no shared case |

Rows 1 and 5 honour the SPI contract that every refusal extends `PaymentException`. A consumer sees, in row 1, a
`PaymentProviderException` where `BankartNotificationException` used to escape; in row 5, an acknowledged event with no
amount where `IllegalArgumentException` used to be thrown; in rows 3 and 4, a refusal earlier than the wire (and a
schedule change that no longer sends `UNKNOWN`).

## Where Go differs from Java on purpose, kept because it is idiom

None of these is observable on the wire or through the SPI's contract.

| Difference | Why it stays |
|---|---|
| `null` is an empty string, a zero `time.Time`, a nil pointer (`*int`, `*bool`, `*payments.Decimal`) or a zero struct in Go | A language without null has no other spelling; `""` is never sent on the wire in either language, so an empty and an absent string are the same thing |
| `payments.Decimal` (an unscaled `big.Int` plus a scale) instead of `BigDecimal` | Same scale rules (`9.99` is not `9.990`), the `BigDecimal(String)` grammar, `toPlainString` rendering; `Equal` is scale-sensitive and `Cmp` is not, as `equals` and `compareTo` are |
| Constructors return an error matching `ErrInvalidArgument`; Java throws `IllegalArgumentException` or `NullPointerException` (one kind in Go) | The refusal and the field it names are the same; the carrier is the language's own. Struct literals bypass constructors, so every request and intent also has `Validate()`, which the client and the adapter call before anything is sent |
| Exception hierarchies versus error types matching a sentinel | `ErrPayment` and `ErrBankart` mirror `PaymentException` and `BankartException` |
| `Event` and `ReturnData` closed by an unexported method; Java's are `sealed` | The compiler's exhaustiveness is Java's; Go cannot enforce an exhaustive switch, so a test lists all fifteen event types and fails on one it does not know |
| Enums are string types holding the Java constant's name (`"CREATE_PENDING"`); the empty string is `null` | Same constant names; `Wire()` and `wireValue()` give the same wire text (`"CREATE-PENDING"`) |
| `context.Context` on `bankart.Client` methods; the SPI takes none | Java's calls block under a timeout. Every Go request is bounded by `Config.Timeout`, and `payments.Provider` mirrors the Java SPI, so `PaymentProvider` runs under a background context bounded by the timeout; a caller who needs cancellation reaches below the SPI to the client |
| `bankart.Clock` (with `FixedClock` for tests) stands in for `java.time.Clock` | Same injection, same fixed clock in tests |
| `Provisional` is a reflective annotation in Java and a doc-comment paragraph beginning `Provisional:` that names the evidence in Go | The annotation has no Go counterpart; no code uses it today |
| Map ordering: keys written sorted in Go, insertion order in Java | A Go map has none: `extraData` and an options request's parameters are written with their keys sorted, and `map[string]ScheduleData` has no document order. The bytes differ only where a map's order carried no meaning, and the signed body is whatever each writer produced |
| `payments/bankart/sim` and `cmd/simrun` versus `SimConnectorRun` in test sources | The commands are the same; the manual-only rule holds in both |

## Adding a difference

Where a Go package differs from the Java one in the same interface, refusals, wire format or status mappings, the
difference is listed here and a test pins it. A difference with no clear answer in the SPI's stated contract is not
settled by the port; it is raised on its own.
