# The provider-neutral SPI

`payments-core` (Go: package `payments`) holds the single `PaymentProvider` entry point and its capability gate, the
value types, the typed refusal hierarchy, and the sealed `PaymentEvent` hierarchy with its `EventHeader`. It has no
runtime dependency, and it stays a module of its own so a consumer of the SPI alone (writing its own adapter, or testing
against `RecordingPaymentProvider`) takes no provider client with it. The recording double is Go's
`payments/paymentstest` and Java's `net.simonovski.payments.testing`.

## PaymentProvider and capabilities

`PaymentProvider` is the whole entry point. Each operation needs a capability and answers with a type:

| Operation | Needs the capability | Answers with |
|---|---|---|
| `id()` | none | a stable lower-case provider id |
| `capabilities()` | none | the immutable set of declared capabilities |
| `startCheckout(PaymentIntent)` | `HOSTED_CHECKOUT` (+ `RECURRING_CHECKOUT`) | `RedirectTarget` |
| `handleWebhook(InboundWebhook)` | `WEBHOOK_SIGNATURE` | one `PaymentEvent` |
| `reconcile(String)` | `RECONCILE` | `SubscriptionSnapshot` |
| `cancelSubscription(String, boolean)` | `SUBSCRIPTIONS` (+ `CANCEL_AT_PERIOD_END`) | `SubscriptionSnapshot` |
| `refund(RefundRequest)` | `REFUND` | `RefundReceipt` |

Calling an operation whose capability the provider does not declare raises `UnsupportedCapabilityException` naming the
capability (Go: `*payments.UnsupportedCapabilityError`, naming the provider and the capability), never a null, a no-op,
or a plausible-looking result that quietly did nothing. `cancelSubscription(ref, true)` on a provider that declares
`SUBSCRIPTIONS` but not `CANCEL_AT_PERIOD_END` is refused rather than cancelling immediately.

The capability set is exactly ten: `HOSTED_CHECKOUT`, `RECURRING_CHECKOUT`, `MACHINE_PAYMENT_URL`,
`WEBHOOK_SIGNATURE`, `REFUND`, `SUBSCRIPTIONS`, `CANCEL_AT_PERIOD_END`, `PLAN_CHANGE`, `RECONCILE`, `TOKENIZATION`.
Callers ask `capabilities()` and call an operation only when it is declared, rather than guessing.

## Values

The core value types are `Money` (a `BigDecimal` plus an ISO 4217 code, three upper-case letters, with no arithmetic:
no addition, proration or currency conversion), `PaymentIntent`, `Recurrence`, `PeriodUnit`, `Plan` (no price),
`Customer`, `RedirectTarget`, `RefundRequest`, `RefundReceipt`, `SubscriptionSnapshot`, `SubscriptionStatus`,
`EffectiveTiming` and `InboundWebhook`.

### A required text is blank when absent, empty, or only white space as Go defines it

Every text the SPI requires (a payment, subscription, refund or merchant reference, an event id, a provider id, a
redirect URL, and the like) is refused as blank when it is absent, empty, or only white space as Go's
`unicode.IsSpace` defines it, in both implementations: U+0009 to U+000D, U+0020, U+0085, U+00A0, U+1680, U+2000 to
U+200A, U+2028, U+2029, U+202F, U+205F and U+3000. Nothing else is white space: U+001C to U+001F and U+200B are
content, so a text of only those is present. A no-break space alone is blank; a file separator (U+001C) alone is not.

Java decides this in `Text.isBlank` and trims with `Text.trim`, never with `String.isBlank`, `String.trim`,
`String.strip` (and its leading and trailing forms), `Character.isWhitespace` or `Character.isSpaceChar` (also as method
references), nor with the regex classes `\s`, `\S`, `\h`, `\H`, `\v`, `\V`, `\p{Space}`, `\p{javaWhitespace}` or
`\p{javaSpaceChar}`. A guard test fails on any such use in the main sources and the sim tooling, and on a scan that
found too few files.

The one exception is the Bankart JSON decimal reader, which keeps Java's white-space set in both languages on purpose:
a numeric string is shape-refused as blank when it is empty or only `Character.isWhitespace` characters (so `U+00A0`,
`U+2007` and `U+202F` are not blank there, and `U+001C` to `U+001F` are), and is otherwise trimmed of characters up to
`U+0020` before it is parsed (`Json.decimal` and `Json.parseDecimal`; Go `jsonx.Reader.Decimal` with `isBlank` and
`strings.TrimFunc`). This scopes the rule to the texts the SPI requires.

## Refusals

Every refusal extends `PaymentException` (unchecked), so one catch covers them all:

- `PaymentDeclinedException`
- `PaymentProviderException`, which carries `outcomeUnknown()`
- `WebhookVerificationException`, which carries `reason()`
- `UnsupportedCapabilityException`

A `PaymentProviderException` with `outcomeUnknown() == true` means the request produced no verdict: a transport
failure, a server error in which the provider states none, or an answer that cannot be read ([bankart.md](bankart.md)).
The caller recovers by asking (`reconcile` or a status lookup), not by resending, which could charge twice. This is
also why the client never retries a payment POST on its own ([roadmap.md](roadmap.md)).

In Go a constructor, builder or `Validate()` that refuses its input returns an error matching
`payments.ErrInvalidArgument` whose message names the field; everything an adapter raises at the SPI boundary matches
`payments.ErrPayment` (see [languages.md](languages.md)).

## Events

`PaymentEvent` is sealed over fifteen events, so a consumer's exhaustive switch stops compiling when a member is added.
(Go closes the interface with an unexported method and tests the list; see [languages.md](languages.md).) Every event
carries an `EventHeader`: `eventId` (dedupe), `provider`, `occurredAt` (order), `acknowledgement` (the exact body to
answer the request with) and `rawPayload`.

| Event | Carries | Notes |
|---|---|---|
| `CheckoutCompleted` | checkoutRef, merchantReference, amount, paymentRef, metadata | the outcome, not the buyer's arrival at a success URL |
| `PaymentSucceeded` | paymentRef, merchantReference, amount, subscriptionRef | subscriptionRef null means a one-off |
| `PaymentFailed` | + subscriptionStatus, declineCode, reason | ONE attempt; not the end of the road |
| `SubscriptionCreated` | status, plan, amount, currentPeriodEnd, trialEndsAt, customerRef | existence, not payment |
| `SubscriptionRenewed` | status, currentPeriodEnd (non-null), plan, amount, paymentRef | the new expiry is the whole point |
| `SubscriptionPlanChanged` | previousPlan, newPlan, timing, effectiveAt | no money, deliberately |
| `SubscriptionCancelled` | status, timing, effectiveAt, reason | read `timing` before revoking anything |
| `SubscriptionExpired` | status, expiredAt | nobody decided it |
| `DunningExhausted` | status, amount, attempts, lastPaymentRef, reason | terminal, unlike `PaymentFailed` |
| `TrialStarted` | trialEndsAt, plan | optional in practice |
| `TrialEnding` | trialEndsAt, amount | a notice, not a state change |
| `Refunded` | refundRef, paymentRef, amount, merchantReference, reason | the money landing, unlike `RefundReceipt` |
| `ChargebackOpened` | paymentRef, chargebackRef, amount, reasonCode, reason | audit fact |
| `ChargebackReversed` | paymentRef, chargebackRef, amount, reason | audit fact |
| `UnknownEvent` | providerEventType + the raw payload | verified but unmodelled |
