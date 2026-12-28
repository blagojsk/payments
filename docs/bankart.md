# Bankart adapter

`payments-bankart` (Go: `payments/bankart`) is a client and `PaymentProvider` for white-label IXOPAY, as Bankart
exposes it. Bankart's `gateway.bankart.si/documentation/apiv3` and IXOPAY's `documentation.ixopay.com` describe the
same API. This document records the wire facts, the client surface, the capabilities the provider declares and refuses,
the status and event mappings, the refusal rules, and the points where the OpenAPI specification and the prose
documentation disagree.

The spec is the provider's own material: the OpenAPI document
(`https://gateway.bankart.si/Schema/V3/OpenApiSpecification.yml`) first, the prose documentation
(`https://gateway.bankart.si/documentation/apiv3`) second. Where a fact was observed on the sim connector, the date of
the run is given (see [sim-connector.md](sim-connector.md)).

## Wire facts

### Endpoints and base URL

Base URL `https://gateway.bankart.si/api/v3`:

- `POST /transaction/{apiKey}/{operation}`, where the operation is `debit`, `preauthorize`, `capture`, `void`,
  `refund`, `register`, `deregister`, `payout` or `incrementalAuthorization`
- `POST /schedule/{apiKey}/start`
- `POST /schedule/{apiKey}/{scheduleId}/{update|pause|continue|cancel}`
- `GET /schedule/{apiKey}/{scheduleId}/get`
- `GET /status/{apiKey}/getByUuid/{uuid}`
- `GET /status/{apiKey}/getByMerchantTransactionId/{id}`
- `POST /options/{apiKey}/{optionsName}`

There is one host. The sim connector's API base URL is the same `https://gateway.bankart.si/api/v3` as the prod
connector's (observed 2026-10-28); only the connector's API key tells a test call from a live one. A request carrying
the sim connector's API key is answered by the sim connector, and the payer's side is simulated.

### Authentication

Every request carries `Authorization: Basic base64(user:password)`. The API key travels as a path segment, never as a
header.

### Request signature

`X-Signature` carries a bare Base64 value, not `Gateway KEY:SIG`: HMAC-SHA512, keyed with the connector's shared
secret, over five components joined by a single `\n`:

```
METHOD
sha512hex(request body, exactly as transmitted)
Content-Type header value
Date header value (X-Date takes precedence)
request URI
```

The inner body hash is hex; the outer HMAC is binary then Base64, not hex. The compact body is hashed and the API key
is substituted in the signed URI.

- The bare-Base64 form follows the prose documentation's worked example, not the OpenAPI specification, which does not
  mention signatures at all (its only `securityScheme` is `basicAuth`). The example reproduces, a test pins it naming
  that source, and on 2026-10-28 the sim connector accepted POSTs and GETs signed this way. An unsigned status lookup
  was refused with `errorCode` 1004 ("Invalid Date header", HTTP 500).
- A callback is signed over the path and query of its `callbackUrl`: `X-Signature` verifies over path-and-query with a
  SHA-512 body digest, and `X-Date` and `Date` carry the same value (observed 2026-10-28).
- Signing is a per-connector setting ("API: Enable Request Signing"), so a connector may legitimately send an unsigned
  callback. The verifier here never accepts one. A notification's `Date` is checked against a window (60 seconds by
  default) before its signature.
- A presented signature is compared with `hmac.Equal` in Go and `MessageDigest.isEqual` in Java, never with `==` or
  `equals`.

### Amounts

Amounts are decimal strings (for example `"15.75"`), at the precision ISO 4217 states for the currency. MKD is
supported, at 2 decimals.

### Writing and reading JSON

The library has no JSON dependency; Go reads and writes through `payments/bankart/internal/jsonx`, Java through
`bankart.internal.Json` and `Codec`.

- **Writing.** Each request is compact JSON, fields in the record's component order, a null field omitted rather than
  written as `null`, every amount a decimal string. The client signs the bytes it sends, so any change here is a wire
  change.
- **Reading.** The accessors are lenient about scalars and strict about shape. They coerce a scalar of the wrong JSON
  type, as the examples need (an amount sent as a string or a number, a `code` sent as `"2016"`, a boolean sent as
  `"false"`), and refuse a value of the wrong shape, so an unreadable response surfaces as `BankartApiException`
  (callback: `BankartNotificationException`), never as a null field. A transaction response carrying
  `"errors":"not-an-array"` is such a case.

### Notifications

Every notification is one `Callback` shape, POSTed to the transaction's `callbackUrl`, with `result` in
{OK, PENDING, ERROR} and `transactionType` in {DEBIT, CAPTURE, DEREGISTER, PREAUTHORIZE, REFUND, REGISTER, VOID,
CHARGEBACK, CHARGEBACK-REVERSAL, PAYOUT, INCREMENTAL-AUTHORIZATION, DISPUTE, DISPUTE-REVERSAL}.

- **Acknowledgement.** HTTP 200 and the literal body `OK`. Anything else and the gateway retries immediately, then at
  1, 5, 15, 60, 120, 180 and 720 minutes, then every 24 hours for 7 days.
- **No `SCHEDULE` type.** A recurring charge arrives as an ordinary transaction callback with `scheduleData`
  populated, with nothing distinguishing "schedule paused" from "schedule cancelled" from "renewal failed". Subscription
  state is inferred from `scheduleData.scheduleStatus` alongside the transaction's own `result`, or polled with
  `reconcile`. This is the most consequential fact about Bankart as a subscription provider.
- **`returnData`** is a `oneOf` discriminated on `_TYPE` in {`cardData`, `phoneData`, `ibanData`, `walletData`}. There
  is no separate SEPA variant; IBAN covers it. Java models it as a sealed `ReturnData` permitting `CardData`,
  `ReturnPhoneData`, `ReturnIbanData` and `ReturnWalletData`. `cardData()` (an `Optional<CardData>`, on `Notification`,
  `TransactionResponse` and `StatusResponse` alike) is the card-only reading, empty for a non-card payment, so a wallet
  payment never fails as an unexpected `CardData`.
- **Error fields** are read under both spellings: `message`/`code` (prose table and every notification example) and
  `errorMessage`/`errorCode` (OpenAPI `Callback`, which has no example and forbids additional properties). Both read
  into `message()`/`code()`; where both arrive the OpenAPI name wins, as the first source. The sim connector sent
  `message`/`code`, with `code` a JSON number (observed 2026-10-28).

### Status API rate limit

The status API is limited to 5 requests per minute per `transactionUuid` or `merchantTransactionId`, answering HTTP 429
beyond it. This is stated in the prose documentation only; the OpenAPI specification states no limit anywhere. A poller
must respect it.

`BankartApiException.httpStatus()` is the status of the response that carried a general error, never an assumed 200.
The general error body, `{"success": false, "errorMessage": ..., "errorCode": ...}`, is the same JSON whatever the
status and the specification gives no status for it, so the status is passed through. A rate-limited lookup (429, with
`errorCode` 1009) is thereby told from a rejected request, and an unreadable response under 503 reports 503.

### An answer is a verdict only when the gateway states one

The gateway answers a real refusal with HTTP 500 (`errorCode` 1004, above), and its published material says nothing
about answers of HTTP 500 and above. A proxy in front of any service can also answer for it, while the payment went
through. So the status alone never makes an answer the gateway's verdict. It is one only when its body can be read and
says one of these:

- **the call's result**, as text that is not blank: `returnType` for a transaction, `newStatus` for a schedule,
  `transactionStatus` for a status lookup. For `/options` it is `success`, a boolean.
- **an `errorCode`, without `success` being true.** Below HTTP 500 any number other than zero counts. Under HTTP 500 and
  above only the codes known to mean that nothing was processed do: 1002 (validation), 1004 (signature), 1009 (rate
  limit), 7040 and 7070 (schedule), 8001 (no such transaction). The published material defines no list of codes, so any
  other one could mean that the gateway failed halfway.
- **`success` true**, below HTTP 500 only.

Everything else (an empty body, HTML, a field of the wrong type, JSON of another shape, `{"success": false}` with no
code) is never a decline. Under a 4xx it is a refusal of the request, and nothing was processed. Under every other
status it is an unknown outcome:

- the client raises `BankartApiException` (Go: `*bankart.APIError`) with `outcomeUnknown()` true, and its HTTP status,
  `errorCode` and raw body kept;
- the provider raises `PaymentProviderException` (Go: `*payments.ProviderError`) with `outcomeUnknown()` true and the
  code, if the answer named one, never `PaymentDeclinedException`.

**The provider reads no more into a verdict than it says.** A checkout has started only on `REDIRECT`, and a refund is
made only on `FINISHED` or `PENDING` with a `uuid`, both with `success` true. Only `returnType` `ERROR` is a decline.
Any other answer, such as a checkout that comes back `FINISHED`, is an unknown outcome: the gateway did not call the
transaction failed, so it may have moved money. The one exception is a `REDIRECT` with `success` true and no
`redirectUrl`: the buyer had no page to pay on, so nothing was paid and it stays a known failure. The client's `debit`,
`register` and `refund` return every such answer as it came; its `startCheckout` and `startRegistration` raise a plain
`BankartException` (Go: `*bankart.Error`) for one, never the decline.

**A duplicate transaction is an unknown outcome under every status**, for a transaction and a status lookup; a schedule
call sends no transaction ID. The OpenAPI specification's example of a general error is `errorCode` 3004, for a
transaction ID that already exists. The second request was refused, but the first may have gone through, so the right
next step is to look it up, not to correct the request and pay again.

**A lookup follows the same rules** (`statusByUuid`, `statusByMerchantTransactionId`, `showSchedule`, `reconcile`),
though it moves no money. It is what a caller asks after an unknown outcome: a failed lookup reported as a stated
refusal reads as "the payment does not exist", and the caller pays again. Unknown means the question is still open:
ask again later, within the rate limit. A lookup that got no answer at all is unknown for the same reason.

## Test access and the sim connector

- **Access is not self-service.** Per Bankart's merchant onboarding guide (§3.1, §4.1 to 4.2) the merchant signs a
  contract with its bank, the bank passes the merchant's data to Bankart, and Bankart customer support (business days
  08:00 to 15:00) sends the portal password by e-mail and the portal username by SMS, to the contacts given at
  registration. Without a bank contract there is nothing for Bankart to issue.
- **Testing runs on the sim connectors** of the merchant's own portal account: the connectors whose names end in
  "Sim", where the payer's side is simulated. Each connector's API Key and Shared Secret are read from the portal's
  Connectors tab; the Public Integration Key there is for payment.js only, which this library does not use. A test card
  on the sim connector's payment page leads to a simulated 3-D Secure screen offering ECI 05, ECI 06, ECI 07 or
  Failed, and the transaction completes with the chosen result.
- **Production** is enabled by hand, after Bankart customer support checks the sim connector logs for the agreed
  tests.
- **The API user's password is generated once**, from the portal's Users tab; regenerating it after go-live breaks the
  production connection. Bankart allows one API user per tenant (per the maintainer, 2026-10-28), so every integration
  on a merchant account, prod connector and sim connector alike, shares it and reuses its existing password. The
  connector's API key decides where a call lands; the API user only authenticates it.
- **A connector enables currencies, transaction types and required data.** What a connector accepts is connector
  configuration, not API capability. The sim connector (observed 2026-10-28) refused EUR and a refund, each with
  `errorCode` 3002, and a debit without the EMV 3-D Secure customer fields (`customer.billingAddress1`,
  `billingCity`, `billingCountry`, `billingPostcode`, `email`) with `errorCode` 1002 naming the missing fields. All were
  transaction errors in `errors` (`returnType` ERROR), not general errors, so no exception is raised.

## Client surface

`BankartClient` (Go: `Client`) has one method per gateway operation. Every transaction operation answers with
`TransactionResponse` and every schedule one with `ScheduleResponse`.

| Method | Call |
|---|---|
| `debit`, `preauthorize`, `capture`, `voidTransaction`, `refund`, `register`, `deregister`, `payout`, `incrementalAuthorization` | `POST /transaction/{apiKey}/{operation}` |
| `startSchedule` | `POST /schedule/{apiKey}/start` |
| `updateSchedule`, `pauseSchedule`, `continueSchedule`, `cancelSchedule` | `POST /schedule/{apiKey}/{scheduleId}/{update\|pause\|continue\|cancel}` |
| `showSchedule` | `GET /schedule/{apiKey}/{scheduleId}/get` |
| `options` | `POST /options/{apiKey}/{optionsName}` |
| `statusByUuid`, `statusByMerchantTransactionId` | `GET /status/{apiKey}/getBy...` |
| `startCheckout`, `startRegistration` | `debit` / `register` narrowed to a `RedirectResult` |

The schedule and options types are `Schedule`, `ScheduleData`, `ScheduleStatus`, `SchedulePeriodUnit`,
`StartScheduleRequest`, `UpdateScheduleRequest`, `ContinueScheduleRequest`, `ScheduleResponse`,
`IncrementalAuthorizationRequest`, `OptionsRequest`, `OptionsResponse`, `Option`, `PayByLink` and `PayByLinkData`.

- **`debit` refuses a `captureInMinutes` by name** rather than sending it. The field applies to `preauthorize`, and a
  gateway that ignored it silently would leave a caller believing in a delayed capture that never happens.
- **A schedule's period unit is required and never `UNKNOWN`.** The embedded `Schedule` refuses an absent unit and
  `SchedulePeriodUnit.UNKNOWN`, naming `periodUnit`, so the literal `UNKNOWN` is never written to the wire (an absent
  unit is a `NullPointerException`, `UNKNOWN` an `IllegalArgumentException`). `StartScheduleRequest` and
  `UpdateScheduleRequest` keep their optional unit, and the codec omits `periodUnit` from their body when the unit is
  absent or `UNKNOWN`. The lenient reader keeps `UNKNOWN` as the value of a response's unrecognised unit. The SPI's
  `PeriodUnit` is a closed enum, so an unrecognised unit cannot reach the adapter in Java; the Go adapter refuses its
  string type's unknown values by name.
- **A redirect with a blank URL is refused.** `RedirectResult` refuses a blank `redirectUrl` (empty or only white space,
  as defined in [spi.md](spi.md)) with an `IllegalArgumentException` naming `redirectUrl`; `null` stays a
  `NullPointerException`. `BankartClient.toRedirect` refuses a `REDIRECT` response whose `redirectUrl` is null or
  blank with a `BankartException`, so `startCheckout` raises `PaymentProviderException` (Go: `*payments.ProviderError`)
  and never lets `IllegalArgumentException` escape. A checkout that came back with no place to send the customer fails
  at the adapter, not at the customer.
- **`/options` is sent credentials anyway.** It is the only operation the specification marks as needing no
  authentication; Basic auth and the signature are sent regardless. An endpoint that ignores them costs nothing, and
  one that does not is a 401 nobody would explain.

## The PaymentProvider

`BankartPaymentProvider` (Go: `bankart.PaymentProvider`) declares eight capabilities: `HOSTED_CHECKOUT`,
`RECURRING_CHECKOUT`, `WEBHOOK_SIGNATURE`, `REFUND`, `SUBSCRIPTIONS`, `PLAN_CHANGE`, `RECONCILE` and `TOKENIZATION`.
Two absences are asserted, not merely omitted:

- `CANCEL_AT_PERIOD_END`: `cancelSchedule` has no deferral, and there is no "cancel at the end of the paid period"
  anywhere in the schedule API, so the capability would be a promise the gateway cannot keep.
  `cancelSubscription(ref, true)` raises `UnsupportedCapabilityException`.
- `MACHINE_PAYMENT_URL`: no non-browser payment rail exists here.

`reconcile(scheduleId)` reads `GET /schedule/{apiKey}/{scheduleId}/get`, the direct answer to a webhook schema that
cannot express subscription state.

### Schedule status

`subscriptionStatus` maps `ScheduleStatus`, matched case-insensitively; `null` and anything unrecognised land on
`UNKNOWN`:

| Wire | Enum | SPI |
|---|---|---|
| `ACTIVE` | `ACTIVE` | `ACTIVE` |
| `PAUSED` | `PAUSED` | `PAUSED` |
| `CANCELLED` | `CANCELLED` | `CANCELLED` |
| `ERROR` | `ERROR` | `PAST_DUE` |
| `CREATE-PENDING` | `CREATE_PENDING` | `INCOMPLETE` |
| `NON-EXISTING` | `NON_EXISTING` | `UNKNOWN` |
| *(absent)* | `UNKNOWN` | `UNKNOWN` |

`ERROR` becomes `PAST_DUE` rather than a cancellation: a schedule the gateway could not charge is a schedule that
still exists, and treating it as ended would revoke access the subscriber may yet pay for.

### Events from a callback

A callback can produce ten events: `CheckoutCompleted`, `PaymentSucceeded`, `PaymentFailed`, `SubscriptionCreated`,
`SubscriptionRenewed`, `SubscriptionCancelled`, `Refunded`, `ChargebackOpened`, `ChargebackReversed` and
`UnknownEvent`. It never produces `SubscriptionExpired`, `DunningExhausted`, `TrialStarted`, `TrialEnding` or
`SubscriptionPlanChanged`: the callback schema carries no `SCHEDULE` type and nothing in the payload states any of
these facts. A consumer that needs one calls `reconcile`.

- A **paused** schedule arrives with nothing saying why, so it becomes `UnknownEvent("schedule-paused")`, never a
  `SubscriptionCancelled` that would revoke access the subscriber has not lost.
- **`PREAUTHORIZE` and `INCREMENTAL-AUTHORIZATION`** become `UnknownEvent` (`"OK:PREAUTHORIZE"`,
  `"OK:INCREMENTAL_AUTHORIZATION"`: the enum name, not the hyphenated wire value). An authorization is not money
  moving, and calling it `PaymentSucceeded` would have a consumer ship goods against a hold.
- **The first charge of a debit-with-register schedule is indistinguishable from a renewal.** Both arrive as a `DEBIT`
  callback carrying `scheduleData`, and are read as `SubscriptionRenewed`, which carries the new expiry, the thing a
  licence gate needs.
- **A renewal without a usable `scheduledAt`** (missing or unparseable) has no new expiry to carry, so it degrades to
  `PaymentSucceeded` with `subscriptionRef` set rather than inventing a date.
- **A webhook currency that is not an ISO code drops the amount.** When a verified webhook carries a currency `Money`
  refuses (not three upper-case letters, such as `eur`), the event is still produced with its amount absent, rather than
  letting `IllegalArgumentException` escape `handleWebhook`. An authenticated notification is acknowledged; a wrong
  amount is worse than none.

### The event id

Every event takes the callback's `uuid` as its event id when it is present and not blank (blank as in
[spi.md](spi.md)), since the gateway keeps it across the retry schedule and a redelivery is deduplicable. A callback
with an absent or blank `uuid` gets `<type>:<merchantTransactionId>`, still stable across redeliveries because both
halves are fixed at the transaction. `<type>` is the name of the parsed transaction type constant, not the wire
spelling (`CHARGEBACK-REVERSAL` is written `CHARGEBACK_REVERSAL`, `INCREMENTAL-AUTHORIZATION`
`INCREMENTAL_AUTHORIZATION`, `DISPUTE-REVERSAL` `DISPUTE_REVERSAL`). An absent or unrecognised `transactionType` is
written `UNKNOWN`, and an absent `merchantTransactionId` as empty text. Examples:

| Callback | Event id |
|---|---|
| `"uuid":"u-1"` | `u-1` |
| `DEBIT`, `"merchantTransactionId":"tx-7"`, no or blank `uuid` | `DEBIT:tx-7` |
| `"uuid":" "` (a no-break space is blank), `DEBIT`, `tx-7` | `DEBIT:tx-7`, an `UnknownEvent` |
| `"uuid":"\u001c"` (a file separator is content), `DEBIT`, `tx-7` | that uuid; `PaymentSucceeded` with it as `paymentRef` |
| `CHARGEBACK-REVERSAL`, `tx-7`, no `uuid` | `CHARGEBACK_REVERSAL:tx-7` |
| `FOO`, `tx-7`, no `uuid` | `UNKNOWN:tx-7` |
| none of the three | `UNKNOWN:` |

### Webhook refusals

- **A missing header is refused by reason.** `handleWebhook` raises `WebhookVerificationException` (Go:
  `*payments.WebhookVerificationError`) with reason `missing-signature-header` when `X-Signature` is absent or blank
  (message `Notification carried no X-Signature header`), and `missing-date-header` when the date is absent or blank
  (message `Notification carried no Date or X-Date header`). The date is the `X-Date` header, else the `Date` header;
  a present but blank `X-Date` is the date, so it does not fall back to `Date`. Blank is the SPI's definition
  ([spi.md](spi.md)), so a header of only `U+00A0` is refused by Go and Java alike. No signature is computed and no
  body is read before these refusals.
- **A verified webhook whose body is not a notification** (signature and `Date` verify, but the body is `this is not
  json`, empty, `[1, 2]` or `{"result":"OK","uuid":"u-1","customer":"nobody"}`) raises `PaymentProviderException`, with
  the cause kept and `outcomeUnknown()` false, instead of letting `BankartNotificationException` escape the SPI (Go:
  `*payments.ProviderError`). It is never `WebhookVerificationException`, because the webhook did authenticate.

### Refunds

`refund` refuses, as `PaymentProviderException` and before any request is sent:

- **A full refund with a null amount.** Bankart's refund requires an explicit amount and currency; there is no "refund
  everything". The refusal says to read the charged amount back with `statusByUuid` first.
- **A request with no `merchantReference`.** `merchantTransactionId` is required, and it is also the idempotency handle
  that stops a retry paying the buyer back twice.

A refund the gateway itself declines surfaces as `PaymentDeclinedException`, distinct from a refused shape.

### Customer

`Customer` carries no VAT field: nothing in Bankart's customer object holds one, and `nationalId` is a personal
identifier rather than a business one. A core `Customer.vatNumber` is therefore dropped, documented at the point it is
dropped. A single `name` is split on the last space. That is right for "Ана Петровска" and wrong for a
compound surname; the guess is stated in the code rather than hidden.

## Where the OpenAPI document and the prose documentation disagree

Each disagreement is settled in code with a comment naming which source won, and each has a test pinning the reading
except three (the `7xxx` codes, the callback transaction types beyond `PAYOUT`, and `IbanData` versus
`ReturnIbanData`), which are recorded here rather than tested.

| The disagreement | How it is read |
|---|---|
| `ScheduleResponse` declares `additionalProperties: false`, yet every error example sends `errorMessage`/`errorCode` (`7040`, `7070`) | Both fields are read; the schema is taken to be wrong about its own examples |
| `ScheduleResponse` declares `registrationId`; the examples send `registrationUuid` | Both spellings are read |
| `NON-EXISTING` is sent by `/schedule/{apiKey}/start`'s own success example and is absent from the spec's `ScheduleStatus` enum | Declared anyway, mapped to `UNKNOWN` |
| `periodLength` is an `integer` on the embedded object and a `number` on `StartSchedule`/`UpdateSchedule` | The narrower of the two, in both places |
| `OptionsResponse.options` is declared an array of `{key, value}`; the endpoint's own 200 example returns a map | Both shapes accepted, by the codec |
| `OptionsResponse` declares `error`; the endpoint's own error example sends `errorMessage` | Both spellings read |
| `/options` is the only operation the specification marks as needing no authentication | Basic auth and the signature are sent anyway |
| `payByLinkData` is `{payByLink, sendViaEmail}` in the OpenAPI schema and `{expiresAt, cancelUrl}` in the prose table and example | The prose is modelled; the schema looks stale |
| `/payByLink/{id}/cancel` appears in no path definition in either source, only inside an example `cancelUrl` value | Nothing calls it; see [roadmap.md](roadmap.md) |
| `payByLinkData` is declared on `StatusResponse` and not on `TransactionResponse` | Modelled where it is declared, with no field invented on the other |
| `StatusResponse.schedules` is a map whose keys the specification never explains | Passed through untouched |
| A callback's error fields are `message`/`code` in the prose and `errorMessage`/`errorCode` in the OpenAPI `Callback` | Both read; the OpenAPI name wins where both arrive |
| Of the `7xxx` schedule codes, only `7040` and `7070` appear anywhere in either source | Only those two are named; the range is not guessed at |
| The prose callback table stops at `PAYOUT`; the OpenAPI enum also carries `INCREMENTAL-AUTHORIZATION`, `DISPUTE` and `DISPUTE-REVERSAL` | The machine-readable source wins; all thirteen are modelled |
| `IbanData` (request) and `ReturnIbanData` (response) look alike | Two schemas, two names: the specification keeps them separate and so does this |
