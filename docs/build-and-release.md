# Build, gates and release

## The reactor

The Java reactor in `java/` has the parent `net.simonovski:payments` and two modules, `payments-core` and
`payments-bankart`, published to Maven Central from one commit at one version. The JDK is 25, with
`maven.compiler.release=25` so the bytecode version and the API surface cannot disagree. The Go module is
`github.com/blagojsk/payments/golang`, in `golang/`; Java packages are `net.simonovski.payments.*`. The licence is
Apache-2.0.

Splitting the two Java modules into separate release trains would let a consumer resolve `payments-core:0.3.0` against
`payments-bankart:0.1.0` and meet the mismatch as a `NoSuchMethodError` at the first webhook, so they are published from
the same commit at the same number. The two languages share no binary, so they take separate numbers.

### Dependencies

- `payments-core` is the provider-neutral SPI, the model, the events, the refusals and `RecordingPaymentProvider`, with
  zero runtime dependencies: `dependency:tree` shows nothing under it. It stays a module of its own, so a consumer of
  the SPI alone takes no Bankart class with it.
- `payments-bankart` is the Bankart (IXOPAY) Transaction API v3 client and its `PaymentProvider`. It depends on
  `payments-core` and nothing more (`dependency:tree -Dscope=runtime` shows that alone), reading and writing JSON
  through its own internal reader and writer.
- No consumer receives Jackson of any generation from this reactor. Jackson appears at `test` scope only, as the
  independent reader the tests assert the wire with. A consumer on Jackson 3 would meet an unwanted Jackson 2 not as a
  version conflict Maven can mediate but as a second, differently-named library nobody asked for.
- WireMock, JUnit and AssertJ are test scope too, and there is no Lombok. A runtime dependency added to either module
  needs a reason in the pull request description, because it costs the module the only thing it promises.
- The root pom imports `jackson-bom` in `dependencyManagement` rather than pinning one Jackson artifact. Pinning
  `jackson-databind` alone, while WireMock brought its own `jackson-core` and `jackson-annotations`, produced databind
  2.22.2 against annotations 2.20, and the first stub failed with `NoClassDefFoundError:
  com/fasterxml/jackson/annotation/JsonSerializeAs`, a class that exists in 2.22 and not in 2.20. Nearest-wins
  mediation cannot see that the three are one library. The BOM keeps the test classpath on one version and adds nothing
  to either module's runtime classpath.

The Go module has no `require` either ([languages.md](languages.md)).

## The local gate

`./gate.sh` runs every gate, in the background with its exit code read:

```bash
mkdir -p logs && ./gate.sh > logs/check.log 2>&1
```

GitHub runs only the release and its own security checks (`.claude/rules/gates.md`). `./gate.sh --quick` runs the quick
part alone; the heavy part (tests) runs under `scripts/gate-lock.sh`, so one machine runs one heavy gate at a time.

The quick part, outside the lock:

- `gofmt -l` prints nothing, `go vet`, and `staticcheck` at a pinned version through `go run`;
- the race detector needs cgo and a C compiler, and the gate fails if they are missing;
- `./mvnw spotless:check` (google-java-format) for Java, so an unformatted source fails before the lock is taken;
- `shellcheck -x -S warning` over every tracked shell script, and `actionlint`;
- the release-decision test `.github/scripts/test-release-tag.sh` and the tests of the gate's own scripts under
  `scripts/`;
- `scripts/check-columns.sh`, which fails a line a branch adds that is over 120 characters in files no formatter owns.

The heavy part, under the lock:

- `golang/coverage.sh` with the race detector: `go test -count=1 -race -cover -coverprofile`, failing when any
  package's statement coverage is below 90%;
- `./mvnw -B -ntp verify` over the whole reactor, with the JaCoCo floors;
- `govulncheck` at a pinned version.

`JAVA_HOME` is resolved to a JDK 25 and the gate does not fall back to another Java: with no JDK 25 it exits non-zero
saying so. Maven is always run over the whole reactor and its own exit code read; a single-module build, or `-pl`
without `-am`, proves nothing.

### What the tests may call

No test calls `gateway.bankart.si`. Bankart's tests run against WireMock (Java) and `httptest` (Go) on loopback, with
fixtures and signature vectors in the root `testdata/`:

- The fixtures in `testdata/bankart/fixtures` are synthetic: written for this library in the shape of the API
  reference's examples, keeping every inconsistency of field shape (string versus number amounts, `"false"` versus
  `true`, `DEBIT` versus `debit`, `_TYPE` versus nested `returnData`), because those inconsistencies are what the
  parsing has to survive. They are not copies of the provider's examples, and they are never captured live traffic.
- `testdata/bankart/signing-vectors.json` is synthetic too, computed independently of the code under test with
  Python's `hmac`. The rule it pins (the compact body is hashed, and the API key is substituted in the signed URI) was
  established by reproducing the provider's published example, which is not copied into this repository.
- `testdata/bankart/parity.json` holds the cases both languages assert ([languages.md](languages.md)).

The sim connector harness, `SimConnectorRun`, lives in `payments-bankart`'s test sources, so `verify` compiles it
against the current API and runs its guard tests against no network. It is never run by the build:

- its name matches no surefire test pattern, and `exec-maven-plugin` has no execution bound to a lifecycle phase;
- it refuses to run under `CI`, or with a connector whose name does not end in "Sim", before reading any credential's
  value or opening a connection;
- its callback listener binds `127.0.0.1` only, and it takes its environment lookup and output streams as arguments and
  returns an exit code (`main` only wires them), as the Go `payments/bankart/sim` does.

See [sim-connector.md](sim-connector.md) for what a manual run is for.

### Coverage

Coverage is gated in each module's own pom, never merged across modules, and a floor only ever rises: it is never
lowered to pass a build, the missing coverage is added instead. Each Java module holds 90% line and 80% branch (JaCoCo);
each Go package 90% statements.

- Each JaCoCo check is one `BUNDLE` rule with no rule-level `<includes>`. On a `BUNDLE` rule those are matched against
  the bundle's name, not class paths, so class-path patterns match nothing and the gate passes at any coverage (found
  2026-10-31, when the old rule passed at 99.5% and 99%). A `BUNDLE` rule already covers exactly the module's main
  classes.
- `payments-core`'s pom comment says what its number covers, because a module of records is the shape where a
  percentage can be met by touching nothing that matters.
- Unreachable code is deleted, not excluded.
- At the last measurement (2026-11-18), `payments-core` measured 99.4% line and 97.2% branch across 206 tests and
  `payments-bankart` 98.1% line and 96.5% branch across 469 tests.

## Releases

A merge into `master` is released by `.github/workflows/release.yml`; it runs no test and no check, since `./gate.sh`
ran every gate before the merge. Each language is versioned from the conventional commits under its own directory
(`scripts/next-version.sh`, with `--prefix v --path java` and `--prefix golang/v --path golang`; below 1.0.0 a breaking
change bumps the minor, `--v0-breaking-minor`). A commit under one directory releases only that language: a merge whose
commits touch only `golang/` finds nothing to release for Java.

- **Tags.** Java releases are `vX.Y.Z`; Go releases are `golang/vX.Y.Z`. A `Release-As: vX.Y.Z` footer on a commit
  under `java/` (`golang/vX.Y.Z` under `golang/`) sets the version. A version not above the latest tag is ignored with a
  warning.
- **The first release of each language is a tag pushed by hand.** Until a language has a tag, a merge skips it. The
  repository starts as a single root commit of the released tree, with no earlier history and no tags. A tag
  pushed by hand on `master` also builds the release of a merge whose run could not tag.
- **Java** is published to Maven Central through the Central Portal, GPG-signed. The version is stamped into the build,
  never committed: the poms stay on a snapshot version and the tag is the one source of the release's version.
- **Go** is released by its `golang/vX.Y.Z` tag, with no registry upload.
- **The release is built from the tagged commit**, not from `master`'s tip, and the release notes list the commits under
  the language's directory since its previous tag. The build refuses a tag that is not on `master` or is already
  released. A failed release is re-run, never re-tagged; a fix is a new version.

### A partly published version

Maven Central refuses to overwrite a version, so before deploying `release.yml` asks Maven Central which of exactly
`payments`, `payments-core` and `payments-bankart` have the version:

| Published | Action |
|---|---|
| none | deploy |
| all three | skip the deploy and cut the release only (the safe re-run) |
| some | fail by name as partly published, and deploy nothing |

The fix for a partly published version is the next version: a releasable `fix(java)` commit under `java/`, or a
`Release-As: vX.Y.Z` footer on a commit under `java/`. A version whose pom is on Maven Central counts as published,
so one that synced incompletely needs the next version too.

### Commit types

On 0.x, a breaking change is a `feat:`, not a `feat!:`, except where the commit says so deliberately: the version says
the surface may still move, and a major bump from 0 would claim a stability this does not have. State the change in the
commit body and in the README instead.

The move to `net.simonovski` is one breaking change in both languages, and the first release of each language after it
is a hand-pushed tag rather than a version the commits compute.

The commit type says which language a commit releases. A Java code commit is `feat(java)`, `fix(java)`,
`style(java)`, `refactor(java)`, `test(java)` or `build(java)` and touches only `java/` (plus `testdata/` or `docs/`).
No commit typed `feat`, `fix`, `refactor` or `perf` touches `golang/` unless it changes Go behaviour, since it would cut
a Go release; a fixture move or a comment fix there is `test:` or `docs:`. A behaviour change in both languages is two
commits, one per language, each with the type of its own release.
