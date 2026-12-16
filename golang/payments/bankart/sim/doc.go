// Package sim is the tooling for the manual run against Bankart's Sim connector, the Go counterpart of the Java
// library's test-source harness (SimConnectorEnvironment, CallbackRecorder, SimConnectorRun).
//
// Terminology: the "sim connector" is Bankart's Sim connector on gateway.bankart.si (this package, the
// BANKART_SIM_* environment variables, the "sim-" transaction id prefix); the "prod connector" is Bankart's
// production; a "virtual connector" is a consumer's own test-only connector.
//
// # The rules this package enforces
//
// The repository's one exception to "never call a live gateway" is a manual run against the sim connector, and
// only on these terms, each of which is a refusal here or a property of the layout:
//
//   - Sim connector credentials only. Bankart hosts its sim connectors on the production host, so the only
//     thing between this tooling and a production payment is that the credentials belong to a connector whose
//     name ends in "Sim". [LoadEnvironment] refuses any other name. The check is a declaration, not a proof:
//     the API key carries no such marker, which is why a prod connector's key must never be put here.
//   - Manual only. [LoadEnvironment] refuses to run when CI is set. The package has no test that calls a
//     non-loopback host: its tests use an httptest gateway and loopback listeners, and the entry point,
//     cmd/simrun, is run by hand and never by the build.
//   - Credentials come from the environment and are never printed: [Environment] masks them in every textual
//     form.
//   - Nothing captured is committed. [LoadEnvironment] refuses a capture directory inside a git working tree,
//     so captured traffic is never written where it could be committed.
//
// The run checklist, which command settles which open question, is
// docs/sim-connector.md.
package sim
