# The sim connector run

Every wire fact in [bankart.md](bankart.md) is read from documentation and an OpenAPI file unless it says it was
observed. A manual run against Bankart's sim connector settles, by observation, what is otherwise only read.
The README's "Open questions" section is the honest statement of what is still assumed; a run's findings go into
this documentation and that section, in the same commit as any code they change,
citing the run's date. A captured body is never quoted or committed.

## The rules

- **One host.** `gateway.bankart.si` serves the portal, the API, the OpenAPI document and the prose documentation. The
  API key decides whether a call reaches the sim connector or the prod connector, so a sim connector run cannot avoid
  the production host. It answered at `https://gateway.bankart.si/api/v3`, the production base URL (observed
  2026-10-28).
- **Sim connector credentials only.** The API key belongs to a connector whose name ends in "Sim". Never a prod
  connector's key. The harness refuses a connector whose name does not end in "Sim", and refuses a CI environment.
- **Manual only.** The maintainer starts it by hand: `go run ./payments/bankart/sim/cmd/simrun <command>` from
  `golang/`, or in Java `./mvnw -pl payments-bankart -am test-compile exec:java -Dexec.args="check"` from `java/`
  (`SimConnectorRun` in `payments-bankart`'s test sources). No test, build, CI job or scheduled task ever calls the
  host; `go test ./...` and `./mvnw verify` stay on loopback and need no credentials.
- **Credentials stay local.** They come from the environment (`BANKART_SIM_*`) or an untracked local file, never from a
  file in the repository, and are never committed, nor is captured traffic. The harness prints no secret and refuses a
  capture directory inside a git working tree.
- **Run for the record.** A run exists to settle what is listed as open below.

## How test access is obtained

From Bankart's merchant onboarding guide, "Use of the Bankart Payment Gateway: Instructions for Merchants" (September
2026):

1. The merchant signs a contract with its bank, which fixes the transaction types it may use (§3.5).
2. The bank passes the merchant's data to Bankart, which registers it (§3.1).
3. Bankart customer support (business days 08:00 to 15:00) sends the portal password and integration instructions by
   e-mail, and the portal username by SMS, to the contacts given at registration (§4.2).
4. In the portal, the Connectors tab lists the connectors; those ending in "Sim" are the sim connectors, for testing.
   "Show" reveals each one's API Key and Shared Secret (§4.2).
5. The Users tab holds the API user. Its password is generated there once, with Reset Password then Generate; the guide
   warns that regenerating it after go-live breaks the production connection (§4.2).
6. Testing uses Bankart's test cards (§4.3); the sim connector shows a simulated 3-D Secure screen offering ECI 05, 06,
   07 or Failed (§4.4). Apple Pay needs a test Apple ID that Bankart registers on request; Google Pay works on the
   hosted page without extra setup (§4.5).
7. The merchant reports the agreed tests complete; Bankart checks the sim connector logs and enables the production
   terminal by hand (§3.1, §4.6).

### What to ask Bankart for

- **Not a separate API user.** Bankart allows one API user per tenant (per the maintainer, 2026-10-28), so every
  integration shares it, using its existing password. Regenerating it breaks production.
- **Sim connectors for every payment method to be tested**, each with request signing ("API: Enable Request Signing")
  turned on, since this library always signs and never accepts an unsigned callback.
- **Every transaction type and currency the contract covers, enabled on the sim connector.** The 2026-10-28 run found
  refunds disabled (`3002`) and EUR not enabled. Refunds on the sim connector are the outstanding item: the maintainer
  asks Bankart customer support to enable them.

## The run

Set the sim connector's credentials in the shell environment: `BANKART_SIM_CONNECTOR` (the connector's name as the
portal shows it, ending in "Sim"), `BANKART_SIM_API_KEY`, `BANKART_SIM_USERNAME`, `BANKART_SIM_PASSWORD` and
`BANKART_SIM_SHARED_SECRET`. If the API user also serves production, use its existing password. For callbacks, start a
tunnel to a local port (default 8099, or `BANKART_SIM_LISTEN_PORT`) and set `BANKART_SIM_CALLBACK_URL` to its public
https URL plus a path with a query string, for example `https://<tunnel>/callback?order=1`; the query string is what
tells the two URI forms apart. Captures go to `BANKART_SIM_CAPTURE_DIR`, by default under the system temp directory.

The commands, each started by hand: `check` (confirm the base URL, connector name and masked API key), `listen` (the
callback recorder, left running in a second terminal), `debit`, `status` and `refund`.

## What it settles

Status: done (observed in the first run, 2026-10-28) or open. The "README Q" numbers are the questions in the README's
"Open questions" section.

| Item | Command | Status | What was observed or what it waits on |
|---|---|---|---|
| Base URL; request signing accepted (README Q2, Q3, Q6) | `debit 1.00 EUR`, expecting a `REDIRECT` | Done | EUR was refused (`3002`, currency not enabled), which still showed signing and the base URL accepted. A refusal with `errorCode` 1004 would mean the signing reading is wrong. The connector also requires the EMV 3-D Secure customer fields (`1002`); the harness now sends them |
| MKD at 2 decimals | `debit 1.00 MKD` | Done | `debit 100.00 MKD` answered `REDIRECT` |
| Signed versus unsigned status lookup (README Q5) | `status <merchantTransactionId>`, within the five a minute allowed per identifier | Done | Signed accepted; unsigned refused (`1004` "Invalid Date header", HTTP 500) |
| Callback body format (README Q1) | pay the `redirectUrl` with the approve test card, choose ECI 05 | Done | JSON, `application/json; charset=utf-8` |
| Callback signature (README Q4) | the same callback | Done | `X-Signature`, path-and-query signed, SHA-512 body digest, `X-Date` equal to `Date`; the library's default verifier accepted it as delivered, on all three callbacks |
| Callback error fields and types (README Q7, the error-field disagreement) | a fresh `debit` paid with the decline test card | Done | `message`/`code`, `code` a JSON number (2021), `amount` a JSON string |
| `referenceUuid` on a refund callback, to link a refund to its debit | `refund <uuid> 1.00 EUR` | Open | Refunds are disabled on the sim connector (`3002` "Transaction Type refund is disabled for this connector", 2026-10-28), so no refund has succeeded and no callback showing whether a refund carries `referenceUuid` or `referenceTransactionId` has been observed. The refused refund's own callback carried neither field. Waits on Bankart customer support enabling refunds on the sim connector, then a refund confirmed on it |
| A refund started in the portal "with Postback", to compare with the refund callback | portal, then `listen` | Open (optional) | Waits on the same: refunds enabled on the sim connector |
| README Q8: schedules carry no `SCHEDULE` type | none | Not attempted | Needs a schedule, which no current consumer uses |
| README Q10: what the gateway answers under HTTP 500 and above | none | Open | One answer observed: 1004 under HTTP 500, above. No command provokes another; one met in a run is recorded here |
| README Q9: `/payByLink/{id}/cancel` | none | Not attempted | Its verb and request shape are unknown. Nothing here guesses at them; a portal-created link's `cancelUrl` is the place to observe them (see [roadmap.md](roadmap.md)) |

The library's own JSON reader and writer was written only after the 2026-10-28 run had exchanged the wire format with
a live gateway. Waiting was the point: rewriting a parser for a format nobody had exchanged would have been rewriting a
guess.

## Status

Mostly done. The first run, on 2026-10-28, settled README questions 1 to 6, the base URL, MKD, the callback error fields
and three connector-configuration facts. Outstanding: a refund confirmed on the sim connector.
