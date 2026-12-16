# Roadmap

What is planned but not built, and what was considered and decided against.

## Planned, not built

### Bankart dispute API

Bankart's dispute API (`/dispute/{apiKey}/{accept|metadata|upload-evidence|submit-evidence}/{uuid}`) exists in the
specification but is not wired into `payments-bankart`. `BankartClient` would gain methods for accepting a dispute,
attaching metadata, and uploading or submitting evidence against a chargeback, and the client surface in
[bankart.md](bankart.md) would gain the endpoints.

It waits because chargebacks are surfaced today as `ChargebackOpened` and `ChargebackReversed` events and nothing acts
on them. It is picked up when a consumer actually contests a chargeback.

### Pay-by-link cancellation

The prose documentation shows a `cancelUrl` pointing at `/api/v3/payByLink/{id}/cancel`, a route absent from the
OpenAPI specification's paths entirely. `BankartClient` would gain a method calling that route, once its verb and
request shape are known.

It waits because both are unknown, inferred only from a field inside an example `cancelUrl` value and never from a
path definition in either source. It is picked up once the route's real verb and shape are observed on the sim
connector ([sim-connector.md](sim-connector.md)).

## Considered and decided against

- **Retrying a POST inside the client.** A library that silently retries a payment POST is a library that
  double-charges. `PaymentProviderException.outcomeUnknown()` exists precisely so the caller can recover by asking
  (`reconcile` or a status lookup) rather than by repeating.
- **A shared `mapper` package, or a `PaymentEventMapper` per adapter.** Each adapter's provider class owns its own
  translation from wire shape to `PaymentEvent`. A shared mapping layer would need to know every provider's shape,
  which is the coupling the SPI ([spi.md](spi.md)) exists to remove.
- **A tenant or account filter on anything.** There is none anywhere in the library, by design; scoping is the
  consumer's own responsibility.
