# payments — repository rules

A provider-neutral payments library with a Bankart (IXOPAY) adapter, in two maintained languages at behavioural
parity: Go, the module `github.com/blagojsk/payments/golang` in `golang/`, and Java, the Maven reactor in `java/`
(`net.simonovski:payments-core` and `net.simonovski:payments-bankart`, packages `net.simonovski.payments.*`, Java 25,
published to Maven Central). `docs/`, `CLAUDE.md`, `README.md`, `LICENSE`, `NOTICE`, `gate.sh`, `scripts/`,
`.github/`, `.claude/` and the fixtures both suites read (`testdata/`) are at the root.

## Never, at all

- **Never call a live gateway**, from a test or otherwise: `gateway.bankart.si` is a production payment system with no
  consequence-free test path. **One exception:** a manual run against the sim connector (below).
- **Never invent a provider field, path, enum value or header.** Each comes from the provider's own published
  material; see "The docs are the spec".
- **Never commit credentials**, captured gateway traffic, or content copied from the provider's documentation.
- **Never set a key, secret or password**, in GitHub or anywhere else. The release workflow names the secrets it reads;
  the maintainer sets them.

## Never, unless explicitly asked

- **Push a tag, or publish.** A merge into master is released by `release.yml` (Java `vX.Y.Z` to Maven Central, Go
  `golang/vX.Y.Z`). A version tag pushed by hand is a release too, and a Maven Central version can never be replaced.
- Add a runtime dependency to either language (below).
- Create, rename or delete the repository, or change its settings or visibility: each such action needs the
  maintainer's own yes.

## The shape

A behaviour change lands in both languages on one branch, proven by the shared fixtures in `testdata/`. A divergence
kept on purpose is recorded in `docs/languages.md`.

- **Go `payments`**, **Java `payments-core`** — the provider-neutral SPI, the events, the refusals, exact decimals;
  Go `payments/paymentstest` and Java's `net.simonovski.payments.testing` — the recording test double (the virtual
  connector for an application's own integration tests). `docs/spi.md`.
- **Go `payments/bankart`**, **Java `payments-bankart`** — the Bankart Transaction API v3 client and its
  `PaymentProvider`, with the request signature (`payments/bankart/signing`, `bankart.signing`) and the manual sim
  connector tooling (`payments/bankart/sim`, `SimConnectorRun` in the Java test sources). Go's JSON reader and writer
  is `payments/bankart/internal/jsonx`, mapped by `codec_read.go` and `codec_write.go`; Java's is
  `bankart.internal.Json` and `Codec`. `docs/bankart.md`.

**Neither implementation has a runtime dependency**, and that is the library's promise rather than a nice-to-have.
Go: `go.mod` lists no `require`, tests use the standard `testing` and `net/http/httptest`, and the gate's tools
(`staticcheck`, `govulncheck`) are pinned and run with `go run <path>@<version>`. Java: `payments-core` has no
dependency and `payments-bankart` has `payments-core` alone; WireMock, Jackson (the independent reader the tests assert
the wire with), JUnit and AssertJ are test scope. Adding a dependency needs a reason in the pull request and in
`docs/build-and-release.md`, and a good one.

## The docs are the spec

Every field name, path, enum value and header comes from the provider's own published material. Do not invent fields,
guess at shapes, or copy them from another integration. If something is needed and not documented, read the source
again first; if it genuinely is not there, model it defensively, say so in a code comment, and record it in the
README's "Open questions" for Bankart. That section is how a reader tells what we know from what we assumed.

Where a source contradicts itself, the reproducible behaviour wins over the prose, and the discrepancy gets a test that
pins it plus a note saying which way we went and why. The signing tests are the worked example.

**Bankart's spec** is the OpenAPI specification (`https://gateway.bankart.si/Schema/V3/OpenApiSpecification.yml`)
first, the prose documentation (`https://gateway.bankart.si/documentation/apiv3`) second. Where they disagree, say which
one a decision followed; the spec is silent on signing and rate limits, and stale on `PayByLinkData`, so "the spec"
alone is not an answer.

**The one exception to "never call a live gateway" is a manual run against the sim connector**, whose connectors are
the ones whose names end in "Sim". There is one host, and the API key decides sim connector or prod connector, so such
a run calls `gateway.bankart.si`, and only on these terms:

- **Sim connector credentials only.** The API key belongs to a connector whose name ends in "Sim"; never a prod
  connector's key.
- **Manual only.** The maintainer starts it by hand (`go run ./payments/bankart/sim/cmd/simrun` from `golang/`, or
  `./mvnw -pl payments-bankart -am test-compile exec:java -Dexec.args="check"` from `java/`). No test, build, CI job or
  scheduled task calls the host: `go test ./...` and `./mvnw verify` stay on loopback and need no credentials.
- **Credentials stay local.** They come from the environment (`BANKART_SIM_*`) or an untracked local file, and are
  never committed, nor is captured traffic.
- **Run for the record.** A run settles what `docs/sim-connector.md` lists as open, and what it observes goes there and
  into the README.

## Testing

**`httptest` in Go and WireMock in Java, never a live host.** The fixtures under `testdata/bankart/fixtures` are
synthetic, written in the shape of the API reference's examples: keep every inconsistency of shape (string and number
amounts, `"false"` and `true`, `DEBIT` and `debit`, `_TYPE` and nested `returnData`), because those are what the parsing
has to survive, and never paste the provider's own example values in. The fixtures, the signature vector and the
parity cases (`testdata/bankart/parity.json`) are read through `golang/internal/fixtures` and Java's `Fixtures`, so
both suites assert the same bytes. Where the two languages word a refusal differently, a shared case asserts the kind
and the field named, never the sentence.

**Assert the wire, never a round trip**: a test reads the request the stub recorded (path, headers, exact body,
recomputed signature) with an independent reader, never by feeding the writer's output to the reader.

**Signature vectors are computed independently**, never by calling the code under test (`openssl` or a script). A
signature is compared with `hmac.Equal` in Go and `MessageDigest.isEqual` in Java, never with `==` or `equals`.

## Before a commit

A new rule or invariant belongs in the relevant `docs/` page, or the README for a consumer-facing one, in the same
commit as the code.

```bash
# every gate, in the background; read its exit code
mkdir -p logs && ./gate.sh > logs/check.log 2>&1
```

## Commits and releases

**Each language is versioned from its own directory, so the commit type says which one a commit releases.** A Java
code commit is `feat(java)`, `fix(java)`, `style(java)`, `refactor(java)`, `test(java)` or `build(java)` and touches
only `java/` (plus `testdata/` or `docs/`). No commit typed `feat`, `fix`, `refactor` or `perf` touches `golang/` unless
it changes Go behaviour, since it would cut a Go release. A behaviour change in both languages is two commits, one per
language. Below 1.0.0, a breaking change bumps the minor.

A push to master tags and releases a language once it has a first tag; the first tag of each is pushed by hand, so the
repository starts as a single root commit of this tree, with no earlier history and no tags. Maven Central refuses to
overwrite a version, so `release.yml` first checks which of the three artifacts (`payments`, `payments-core`,
`payments-bankart`) has it: none, deploy; all, skip the deploy and cut the release only (the safe re-run); some, fail by
name as partially published. A broken release needs the next version: a releasable commit under `java/`, or a
`Release-As: vX.Y.Z` footer on a commit under `java/` (`golang/vX.Y.Z` under `golang/`). A merge whose queued run a
later merge replaced ships in that later version; a hand-pushed tag whose queued run was replaced is re-run, since
`release-tag.sh` builds a tag that has no release yet.
