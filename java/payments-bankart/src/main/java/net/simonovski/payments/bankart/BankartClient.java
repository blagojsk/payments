package net.simonovski.payments.bankart;

import java.io.IOException;
import java.math.BigDecimal;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Clock;
import java.time.Duration;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.function.Function;
import net.simonovski.payments.bankart.exception.BankartApiException;
import net.simonovski.payments.bankart.exception.BankartException;
import net.simonovski.payments.bankart.exception.BankartTransactionException;
import net.simonovski.payments.bankart.exception.BankartTransportException;
import net.simonovski.payments.bankart.internal.Codec;
import net.simonovski.payments.bankart.internal.Json;
import net.simonovski.payments.bankart.model.CaptureRequest;
import net.simonovski.payments.bankart.model.ContinueScheduleRequest;
import net.simonovski.payments.bankart.model.DeregisterRequest;
import net.simonovski.payments.bankart.model.IncrementalAuthorizationRequest;
import net.simonovski.payments.bankart.model.OptionsRequest;
import net.simonovski.payments.bankart.model.OptionsResponse;
import net.simonovski.payments.bankart.model.PaymentRequest;
import net.simonovski.payments.bankart.model.PayoutRequest;
import net.simonovski.payments.bankart.model.RedirectResult;
import net.simonovski.payments.bankart.model.RefundRequest;
import net.simonovski.payments.bankart.model.RegisterRequest;
import net.simonovski.payments.bankart.model.ReturnType;
import net.simonovski.payments.bankart.model.ScheduleResponse;
import net.simonovski.payments.bankart.model.StartScheduleRequest;
import net.simonovski.payments.bankart.model.StatusResponse;
import net.simonovski.payments.bankart.model.TransactionResponse;
import net.simonovski.payments.bankart.model.UpdateScheduleRequest;
import net.simonovski.payments.bankart.model.VoidRequest;
import net.simonovski.payments.bankart.signing.HmacSigner;
import net.simonovski.payments.internal.Text;

/**
 * A client for one Bankart gateway connector.
 *
 * <p>Thread-safe and intended to be built once and shared; it holds a {@link HttpClient}, which is
 * expensive to create and safe to reuse.
 *
 * <h2>What throws and what does not</h2>
 *
 * A declined card is an outcome, not a failure of the call: the operation methods return a {@link
 * TransactionResponse} with {@code returnType = ERROR} and let the caller decide. What does throw
 * is everything the caller got wrong or cannot proceed past — a rejected signature, invalid request
 * data, an answer that states no verdict ({@link BankartApiException#outcomeUnknown()}), a
 * transport failure ({@link BankartTransportException}), or a convenience method whose promised
 * shape did not arrive ({@link #startCheckout}).
 */
public final class BankartClient {

  private static final String CONTENT_TYPE = "application/json; charset=utf-8";

  /**
   * Pause and cancel declare a request body whose schema permits no properties at all ({@code
   * maxProperties: 0}), and mark it required. An empty object is the only body that satisfies both;
   * sending no body would fail the "required" half.
   */
  private static final String EMPTY_BODY = "{}";

  // The field that carries each kind of answer's verdict. Under a server error, an answer without
  // it is not the gateway's: see statesVerdict.
  private static final String TRANSACTION_VERDICT = "returnType";
  private static final String SCHEDULE_VERDICT = "newStatus";
  private static final String STATUS_VERDICT = "transactionStatus";
  private static final String OPTIONS_VERDICT = "success";

  /** The general error codes known to mean that nothing was processed. */
  private static final Set<Integer> REFUSALS = Set.of(1002, 1004, 1009, 7040, 7070, 8001);

  /**
   * Refuses a transaction ID the gateway already has: the first of the two may have gone through.
   */
  private static final int DUPLICATE_TRANSACTION = 3004;

  private final BankartConfig config;
  private final HttpClient httpClient;
  private final HmacSigner signer;
  private final Clock clock;

  public BankartClient(final BankartConfig config) {
    this(
        config,
        HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(10)).build(),
        Clock.systemUTC());
  }

  public BankartClient(final BankartConfig config, final HttpClient httpClient, final Clock clock) {
    this.config = Objects.requireNonNull(config, "config");
    this.httpClient = Objects.requireNonNull(httpClient, "httpClient");
    this.clock = Objects.requireNonNull(clock, "clock");
    this.signer = config.signsRequests() ? new HmacSigner(config.sharedSecret()) : null;
  }

  public BankartConfig config() {
    return config;
  }

  /** A complete customer-to-merchant payment. */
  public TransactionResponse debit(final PaymentRequest request) {
    if (request.captureInMinutes() != null) {
      throw new IllegalArgumentException("captureInMinutes applies to preauthorize, not debit");
    }
    return transaction("debit", request);
  }

  /** Reserves the amount on the customer's instrument, to be completed by {@link #capture}. */
  public TransactionResponse preauthorize(final PaymentRequest request) {
    return transaction("preauthorize", request);
  }

  public TransactionResponse capture(final CaptureRequest request) {
    return transaction("capture", request);
  }

  public TransactionResponse voidTransaction(final VoidRequest request) {
    return transaction("void", request);
  }

  public TransactionResponse refund(final RefundRequest request) {
    return transaction("refund", request);
  }

  /** Stores an instrument for later use without charging it. */
  public TransactionResponse register(final RegisterRequest request) {
    return transaction("register", request);
  }

  public TransactionResponse deregister(final DeregisterRequest request) {
    return transaction("deregister", request);
  }

  public TransactionResponse payout(final PayoutRequest request) {
    return transaction("payout", request);
  }

  /**
   * Raises or prolongs an authorization taken earlier by {@link #preauthorize}.
   *
   * <p>The request's amount is the increment, not the new total.
   */
  public TransactionResponse incrementalAuthorization(
      final IncrementalAuthorizationRequest request) {
    return transaction("incrementalAuthorization", request);
  }

  /**
   * Starts a schedule against an instrument registered by an earlier register, debit-with-register
   * or preauthorize-with-register.
   *
   * <p>The alternative is to start it inline, by attaching a {@link
   * net.simonovski.payments.bankart.model.Schedule} to that transaction in the first place.
   */
  public ScheduleResponse startSchedule(final StartScheduleRequest request) {
    return schedule("/schedule/" + config.apiKey() + "/start", serialize(request));
  }

  /** Changes a running schedule in place — price, cadence or registration. */
  public ScheduleResponse updateSchedule(
      final String scheduleId, final UpdateScheduleRequest request) {
    return schedule(schedulePath(scheduleId, "update"), serialize(request));
  }

  /** The schedule as the gateway sees it now, which is how a subscription is reconciled. */
  public ScheduleResponse showSchedule(final String scheduleId) {
    URI uri = resolve(schedulePath(scheduleId, "get"));
    return convert(send(get(uri), uri, SCHEDULE_VERDICT), Codec::scheduleResponse);
  }

  /** Stops billing without ending the schedule; {@link #continueSchedule} resumes it. */
  public ScheduleResponse pauseSchedule(final String scheduleId) {
    return schedule(schedulePath(scheduleId, "pause"), EMPTY_BODY);
  }

  /** Resumes a paused schedule on the date the request names. */
  public ScheduleResponse continueSchedule(
      final String scheduleId, final ContinueScheduleRequest request) {
    return schedule(schedulePath(scheduleId, "continue"), serialize(request));
  }

  /**
   * Ends a schedule.
   *
   * <p>It takes effect at once and there is no deferred form: no field anywhere in the API asks for
   * a cancellation at the end of the paid period.
   */
  public ScheduleResponse cancelSchedule(final String scheduleId) {
    return schedule(schedulePath(scheduleId, "cancel"), EMPTY_BODY);
  }

  /**
   * An adapter's published list — the banks behind an online-banking method, typically.
   *
   * <p>{@code optionsName} is a path segment rather than a body field: it names the adapter's list,
   * and the request body carries only that adapter's own parameters.
   *
   * <p>This is the one operation in the API that requires no authentication. Basic auth and the
   * signature are sent anyway, since a gateway that ignores credentials it did not ask for costs
   * nothing and one connector's configuration is not a reason to build a second request path.
   */
  public OptionsResponse options(final String optionsName, final OptionsRequest request) {
    URI uri = resolve("/options/" + config.apiKey() + "/" + encodePathSegment(optionsName));
    return convert(
        send(post(uri, serialize(request)), uri, OPTIONS_VERDICT), Codec::optionsResponse);
  }

  /**
   * Starts a hosted-page checkout and insists on getting somewhere to send the customer.
   *
   * <p>Persist the returned {@code uuid} against your order before redirecting. The notification
   * that decides the payment arrives independently of the customer's browser, and may arrive first.
   *
   * @throws BankartTransactionException if the gateway declined the transaction outright
   * @throws BankartException if it answered with something other than a redirect — a connector
   *     configured for server-to-server use, typically. The buyer may have been charged: look the
   *     transaction up
   */
  public RedirectResult startCheckout(final PaymentRequest request) {
    return toRedirect(debit(request));
  }

  /** The same, for storing an instrument through the hosted page rather than charging it. */
  public RedirectResult startRegistration(final RegisterRequest request) {
    return toRedirect(register(request));
  }

  static RedirectResult toRedirect(final TransactionResponse response) {
    if (response.returnType() == ReturnType.ERROR) {
      throw new BankartTransactionException(response);
    }
    if (!response.success() || !response.isRedirect() || Text.isBlank(response.redirectUrl())) {
      throw new BankartException(
          "Expected a REDIRECT for a hosted checkout but the gateway answered %s (uuid \"%s\", success %s)"
              .formatted(response.returnType(), response.uuid(), response.success()));
    }
    return RedirectResult.from(response);
  }

  /**
   * The recovery path after a timeout: a transaction may exist even though no response reached you,
   * and this settles it without risking a second charge.
   *
   * <p><strong>Rate limited to 5 requests per minute per {@code uuid}</strong>, after which the
   * gateway answers HTTP 429 — so this is a recovery path and not a polling loop. Budget the five
   * for the cases that matter: a timed-out call, a customer asking, an operator investigating.
   */
  public StatusResponse statusByUuid(final String uuid) {
    return status("getByUuid", uuid);
  }

  /**
   * The same lookup, keyed on the identifier YOU chose — which is what makes it usable after a
   * timeout, when no gateway UUID ever reached you.
   *
   * <p><strong>Rate limited to 5 requests per minute per {@code merchantTransactionId}</strong>,
   * after which the gateway answers HTTP 429. The budget is per identifier, so retrying the same
   * lookup in a tight loop exhausts it for that one transaction and nothing else.
   */
  public StatusResponse statusByMerchantTransactionId(final String merchantTransactionId) {
    return status("getByMerchantTransactionId", merchantTransactionId);
  }

  private TransactionResponse transaction(final String operation, final Object request) {
    URI uri = resolve("/transaction/" + config.apiKey() + "/" + operation);
    String body = serialize(request);
    Reply reply = send(post(uri, body), uri, TRANSACTION_VERDICT);
    raiseIfGeneralError(reply);
    return convert(reply, Codec::transactionResponse);
  }

  private StatusResponse status(final String operation, final String identifier) {
    URI uri =
        resolve(
            "/status/" + config.apiKey() + "/" + operation + "/" + encodePathSegment(identifier));
    Reply reply = send(get(uri), uri, STATUS_VERDICT);
    raiseIfGeneralError(reply);
    return convert(reply, Codec::statusResponse);
  }

  /**
   * A schedule failure is NOT raised as a general error, unlike a transaction's. Its documented
   * failure body is a {@code ScheduleResponse} carrying {@code oldStatus} and {@code newStatus}
   * alongside the code — 7070, a schedule status that does not allow the operation, is only
   * actionable if the caller can see what the status actually is, and throwing would discard
   * exactly that.
   */
  private ScheduleResponse schedule(final String path, final String body) {
    URI uri = resolve(path);
    return convert(send(post(uri, body), uri, SCHEDULE_VERDICT), Codec::scheduleResponse);
  }

  private String schedulePath(final String scheduleId, final String operation) {
    return "/schedule/" + config.apiKey() + "/" + encodePathSegment(scheduleId) + "/" + operation;
  }

  private HttpRequest post(final URI uri, final String body) {
    HttpRequest.Builder builder =
        HttpRequest.newBuilder(uri)
            .timeout(config.timeout())
            .header("Content-Type", CONTENT_TYPE)
            .header("Accept", "application/json")
            .header("Authorization", basicAuth())
            .POST(HttpRequest.BodyPublishers.ofString(body, StandardCharsets.UTF_8));
    sign(builder, "POST", body.getBytes(StandardCharsets.UTF_8), uri);
    return builder.build();
  }

  private HttpRequest get(final URI uri) {
    HttpRequest.Builder builder =
        HttpRequest.newBuilder(uri)
            .timeout(config.timeout())
            .header("Content-Type", CONTENT_TYPE)
            .header("Accept", "application/json")
            .header("Authorization", basicAuth())
            .GET();
    // The docs describe signing only for the transaction API's POSTs. A GET has no body, so the
    // body component is the hash of zero bytes; the Content-Type is sent (unusual on a GET) so
    // that both sides have the same string to sign.
    sign(builder, "GET", new byte[0], uri);
    return builder.build();
  }

  private void sign(
      final HttpRequest.Builder builder, final String method, final byte[] body, final URI uri) {
    if (signer == null) {
      return;
    }
    String date = HmacSigner.formatDate(clock.instant());
    String signature = signer.sign(method, body, CONTENT_TYPE, date, signedUri(uri));
    // Both headers carry the same value. Date is what the docs require and java.net.http does
    // permit setting it; X-Date is sent as well because the docs give it precedence, so if
    // anything between here and the gateway rewrites Date, the signed value still arrives.
    builder.header("Date", date);
    builder.header("X-Date", date);
    builder.header("X-Signature", signature);
  }

  /** The path the gateway signs — with the API key substituted, and the query string if any. */
  private static String signedUri(final URI uri) {
    String query = uri.getRawQuery();
    return query == null ? uri.getRawPath() : uri.getRawPath() + "?" + query;
  }

  /**
   * A parsed body together with the status it arrived under. The status travels with the body
   * because the general error shape is the same JSON whether it comes back as 200, 401 or 429, and
   * a caller budgeting status lookups can only tell rate limiting from a rejected request by the
   * status.
   */
  private record Reply(int status, Map<String, Object> json, String body) {}

  private Reply send(final HttpRequest request, final URI uri, final String verdict) {
    HttpResponse<String> response;
    try {
      response =
          httpClient.send(request, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
    } catch (IOException e) {
      throw new BankartTransportException("Request to " + uri + " failed", e);
    } catch (InterruptedException e) {
      Thread.currentThread().interrupt();
      throw new BankartTransportException("Request to " + uri + " was interrupted", e);
    }

    String body = response.body();
    boolean unknown = mayHaveProcessed(response.statusCode());
    if (Text.isBlank(body)) {
      throw new BankartApiException(
          "Gateway returned a non-JSON body", 0, response.statusCode(), body, unknown);
    }
    Object parsed;
    try {
      parsed = Json.parse(body);
    } catch (Json.SyntaxException e) {
      throw new BankartApiException(
          "Gateway returned an unparseable body (HTTP " + response.statusCode() + ")",
          0,
          response.statusCode(),
          body,
          unknown);
    }
    if (!(parsed instanceof Map<?, ?>)) {
      throw new BankartApiException(
          "Gateway returned a non-JSON body", 0, response.statusCode(), body, unknown);
    }
    @SuppressWarnings("unchecked")
    Map<String, Object> json = (Map<String, Object>) parsed;
    if (!statesVerdict(response.statusCode(), json, verdict)) {
      throw new BankartApiException(
          errorMessage(
              json, "Gateway answered HTTP " + response.statusCode() + " without a verdict"),
          lenientInt(json.get("errorCode")),
          response.statusCode(),
          body,
          unknown);
    }
    return new Reply(response.statusCode(), json, body);
  }

  private static boolean isServerError(final int status) {
    return status >= 500;
  }

  /**
   * Whether an answer without a verdict leaves the outcome open. Only a 4xx says by itself that the
   * request was refused.
   */
  private static boolean mayHaveProcessed(final int status) {
    return status < 400 || isServerError(status);
  }

  /**
   * Tells the gateway's own answer from one written by whatever stands in front of it. The status
   * cannot decide: the gateway refuses a bad signature with HTTP 500 and {@code errorCode} 1004.
   */
  private static boolean statesVerdict(
      final int status, final Map<String, Object> json, final String verdict) {
    if (namesResult(json, verdict)) {
      return true;
    }
    int code = lenientInt(json.get("errorCode"));
    return isServerError(status)
        ? REFUSALS.contains(code) && !claimsSuccess(json)
        : code != 0 || claimsSuccess(json);
  }

  private static boolean namesResult(final Map<String, Object> json, final String field) {
    return switch (json.get(field)) {
      case Boolean ignored -> field.equals(OPTIONS_VERDICT);
      case String text -> !Text.isBlank(text);
      case null, default -> false;
    };
  }

  private static String errorMessage(final Map<String, Object> json, final String fallback) {
    return json.get("errorMessage") instanceof String text ? text : fallback;
  }

  private static boolean claimsSuccess(final Map<String, Object> json) {
    return "true".equalsIgnoreCase(String.valueOf(json.get("success")));
  }

  /**
   * The general error shape — {@code {"success": false, "errorMessage": ..., "errorCode": ...}} —
   * is distinguished from a failed transaction by having no {@code returnType}. Authentication and
   * signature rejections arrive this way, and no amount of retrying will change them.
   *
   * <p>Read leniently on purpose: this decides whether to raise at all, so a malformed field here
   * must not turn a gateway refusal into a parse failure that hides the refusal's own code.
   */
  private void raiseIfGeneralError(final Reply reply) {
    Map<String, Object> json = reply.json();
    if (namesResult(json, TRANSACTION_VERDICT) || json.get("errorCode") == null) {
      return;
    }
    if (!claimsSuccess(json)) {
      int code = lenientInt(json.get("errorCode"));
      throw new BankartApiException(
          errorMessage(json, "Gateway rejected the request"),
          code,
          reply.status(),
          reply.body(),
          code == DUPLICATE_TRANSACTION);
    }
  }

  /** The integer part, or 0 for anything that is not a 32-bit number. */
  private static int lenientInt(final Object value) {
    try {
      BigDecimal number = new BigDecimal(Text.trim(String.valueOf(value)));
      boolean fits =
          number.compareTo(BigDecimal.valueOf(Integer.MIN_VALUE - 1L)) > 0
              && number.compareTo(BigDecimal.valueOf(Integer.MAX_VALUE + 1L)) < 0;
      return fits ? number.intValue() : 0;
    } catch (NumberFormatException e) {
      return 0;
    }
  }

  private static <T> T convert(final Reply reply, final Function<Map<String, Object>, T> reader) {
    try {
      return reader.apply(reply.json());
    } catch (RuntimeException e) {
      throw new BankartApiException(
          "Could not read the gateway's response",
          0,
          reply.status(),
          reply.body(),
          mayHaveProcessed(reply.status()));
    }
  }

  private static String serialize(final Object request) {
    try {
      return Codec.write(request);
    } catch (RuntimeException e) {
      throw new BankartException("Could not serialise the request", e);
    }
  }

  private URI resolve(final String path) {
    return URI.create(config.baseUrl() + path);
  }

  private static String encodePathSegment(final String value) {
    return java.net.URLEncoder.encode(value, StandardCharsets.UTF_8).replace("+", "%20");
  }

  private String basicAuth() {
    String credentials = config.username() + ":" + config.password();
    return "Basic "
        + java.util.Base64.getEncoder()
            .encodeToString(credentials.getBytes(StandardCharsets.UTF_8));
  }
}
