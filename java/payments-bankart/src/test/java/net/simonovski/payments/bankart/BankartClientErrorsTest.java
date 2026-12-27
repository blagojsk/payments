package net.simonovski.payments.bankart;

import static com.github.tomakehurst.wiremock.client.WireMock.aResponse;
import static com.github.tomakehurst.wiremock.client.WireMock.any;
import static com.github.tomakehurst.wiremock.client.WireMock.anyUrl;
import static com.github.tomakehurst.wiremock.client.WireMock.get;
import static com.github.tomakehurst.wiremock.client.WireMock.post;
import static com.github.tomakehurst.wiremock.client.WireMock.urlEqualTo;
import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatExceptionOfType;

import com.github.tomakehurst.wiremock.http.Fault;
import java.math.BigDecimal;
import java.net.URI;
import java.time.Duration;
import java.util.Map;
import java.util.function.Consumer;
import java.util.stream.Stream;
import net.simonovski.payments.bankart.exception.BankartApiException;
import net.simonovski.payments.bankart.exception.BankartException;
import net.simonovski.payments.bankart.exception.BankartTransactionException;
import net.simonovski.payments.bankart.exception.BankartTransportException;
import net.simonovski.payments.bankart.model.CaptureRequest;
import net.simonovski.payments.bankart.model.ContinueScheduleRequest;
import net.simonovski.payments.bankart.model.DeregisterRequest;
import net.simonovski.payments.bankart.model.IncrementalAuthorizationRequest;
import net.simonovski.payments.bankart.model.OptionsRequest;
import net.simonovski.payments.bankart.model.PaymentRequest;
import net.simonovski.payments.bankart.model.PayoutRequest;
import net.simonovski.payments.bankart.model.RefundRequest;
import net.simonovski.payments.bankart.model.RegisterRequest;
import net.simonovski.payments.bankart.model.ReturnType;
import net.simonovski.payments.bankart.model.ScheduleStatus;
import net.simonovski.payments.bankart.model.StartScheduleRequest;
import net.simonovski.payments.bankart.model.StatusResponse;
import net.simonovski.payments.bankart.model.TransactionResponse;
import net.simonovski.payments.bankart.model.TransactionType;
import net.simonovski.payments.bankart.model.UpdateScheduleRequest;
import net.simonovski.payments.bankart.model.VoidRequest;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;

/**
 * The line this class holds is that a declined card and a broken integration are different events.
 * Conflating them is how a payments client ends up retrying something it should have surfaced, or
 * surfacing something it should have retried.
 */
class BankartClientErrorsTest extends GatewayTestBase {

  private static final PaymentRequest ANY_DEBIT =
      PaymentRequest.builder("tx", new BigDecimal("9.99"), "EUR").build();

  @Test
  @DisplayName("a declined transaction is returned, not thrown")
  void declineIsAnOutcome() {
    stubTransaction(
        "debit",
        """
                {
                  "success": false,
                  "uuid": "7f3c91e2a4d05b8e6c15",
                  "purchaseId": "20260321-7f3c91e2a4d05b8e6c15",
                  "returnType": "ERROR",
                  "paymentMethod": "Creditcard",
                  "errors": [
                    {
                      "errorMessage": "Request failed",
                      "errorCode": 1000,
                      "adapterMessage": "Invalid parameters given",
                      "adapterCode": "1234"
                    }
                  ]
                }""");

    TransactionResponse response = client().debit(ANY_DEBIT);

    assertThat(response.isError()).isTrue();
    assertThat(response.returnType()).isEqualTo(ReturnType.ERROR);
    assertThat(response.errors()).hasSize(1);
    assertThat(response.errors().get(0).errorCode()).isEqualTo(1000);
    assertThat(response.errors().get(0).errorMessage()).isEqualTo("Request failed");
    assertThat(response.errors().get(0).adapterCode()).isEqualTo("1234");
    assertThat(response.errors().get(0).adapterMessage()).isEqualTo("Invalid parameters given");
  }

  @Test
  @DisplayName("a rejected signature throws, because no retry will fix it")
  void generalErrorThrows() {
    stubTransaction(
        "debit",
        """
                {
                  "success": false,
                  "errorMessage": "Signature invalid",
                  "errorCode": 1004
                }""");

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .satisfies(
            e -> {
              assertThat(e.errorCode()).isEqualTo(1004);
              assertThat(e.getMessage()).isEqualTo("Signature invalid");
              assertThat(e.rawBody()).contains("1004");
            });
  }

  @Test
  void reportsRateLimitingByCode() {
    stubTransaction(
        "debit",
        "{\"success\": false, \"errorMessage\": \"Too many requests\", \"errorCode\": 1009}");

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .satisfies(e -> assertThat(e.errorCode()).isEqualTo(1009));
  }

  @Test
  @DisplayName("a general error carries the HTTP status it arrived under, not an assumed 200")
  void generalErrorKeepsItsHttpStatus() {
    // The body is the OpenAPI spec's own "general error, e.g. validation" example. The spec gives
    // no status for it, which is exactly why the status is passed through rather than assumed.
    gateway.stubFor(
        post(urlEqualTo(transactionPath("debit")))
            .willReturn(
                aResponse()
                    .withStatus(400)
                    .withBody(
                        "{\"success\": false, \"errorMessage\": \"root: 'amount' is required\", \"errorCode\": 1002}")));

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .satisfies(
            e -> {
              assertThat(e.httpStatus()).isEqualTo(400);
              assertThat(e.errorCode()).isEqualTo(1002);
            });
  }

  @Test
  @DisplayName("a rate-limited status lookup reports 429, so a poller can tell it from a rejection")
  void rateLimitedStatusLookupReports429() {
    gateway.stubFor(
        get(urlEqualTo("/api/v3/status/" + API_KEY + "/getByMerchantTransactionId/order-1"))
            .willReturn(
                aResponse()
                    .withStatus(429)
                    .withBody(
                        "{\"success\": false, \"errorMessage\": \"Too many requests\", \"errorCode\": 1009}")));

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().statusByMerchantTransactionId("order-1"))
        .satisfies(
            e -> {
              assertThat(e.httpStatus()).isEqualTo(429);
              assertThat(e.errorCode()).isEqualTo(1009);
            });
  }

  @Test
  void generalErrorUnder200StillReports200() {
    stubTransaction(
        "debit",
        "{\"success\": false, \"errorMessage\": \"Signature invalid\", \"errorCode\": 1004}");

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .satisfies(e -> assertThat(e.httpStatus()).isEqualTo(200));
  }

  @Test
  void unreadableResponseShapeKeepsItsHttpStatus() {
    gateway.stubFor(
        post(urlEqualTo(transactionPath("debit")))
            .willReturn(
                aResponse()
                    .withStatus(503)
                    .withBody("{\"returnType\":\"FINISHED\",\"errors\":\"not-an-array\"}")));

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .satisfies(e -> assertThat(e.httpStatus()).isEqualTo(503));
  }

  @Test
  void rejectsANonJsonBody() {
    gateway.stubFor(
        post(urlEqualTo(transactionPath("debit")))
            .willReturn(aResponse().withStatus(502).withBody("<html>Bad Gateway</html>")));

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .satisfies(e -> assertThat(e.httpStatus()).isEqualTo(502));
  }

  @Test
  void rejectsAJsonBodyThatIsNotAnObject() {
    gateway.stubFor(
        post(urlEqualTo(transactionPath("debit")))
            .willReturn(aResponse().withStatus(200).withBody("[]")));

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .withMessageContaining("non-JSON body");
  }

  @Test
  void rejectsAnEmptyBody() {
    gateway.stubFor(
        post(urlEqualTo(transactionPath("debit")))
            .willReturn(aResponse().withStatus(200).withBody("")));

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT));
  }

  @Test
  @DisplayName("a response whose fields cannot be read is an API error, not a silent null")
  void rejectsAnUnreadableResponseShape() {
    stubTransaction("debit", "{\"returnType\":\"FINISHED\",\"errors\":\"not-an-array\"}");

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .withMessageContaining("Could not read");
  }

  @Test
  @DisplayName("a dropped connection is a transport failure: the outcome is unknown, not failed")
  void connectionFaultsAreTransportFailures() {
    gateway.stubFor(
        post(urlEqualTo(transactionPath("debit")))
            .willReturn(aResponse().withFault(Fault.CONNECTION_RESET_BY_PEER)));

    assertThatExceptionOfType(BankartTransportException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .withMessageContaining("failed");
  }

  @Test
  void timeoutsAreTransportFailures() {
    // The delay is kept short and the client's deadline far shorter, rather than the reverse.
    // A long in-flight response outlives the test and can still be arriving while the next one
    // resets the stubs — the only cross-test race this suite has room for.
    gateway.stubFor(
        post(urlEqualTo(transactionPath("debit")))
            .willReturn(aResponse().withStatus(200).withFixedDelay(600).withBody("{}")));
    BankartClient impatient = new BankartClient(signingConfig().withTimeout(Duration.ofMillis(50)));

    assertThatExceptionOfType(BankartTransportException.class)
        .isThrownBy(() -> impatient.debit(ANY_DEBIT));
  }

  @Test
  void unreachableHostsAreTransportFailures() {
    BankartClient offline =
        new BankartClient(
            BankartConfig.of(URI.create("http://127.0.0.1:1/api/v3"), API_KEY, USERNAME, PASSWORD));

    assertThatExceptionOfType(BankartTransportException.class)
        .isThrownBy(() -> offline.debit(ANY_DEBIT));
  }

  static Stream<Arguments> everyOperation() {
    BigDecimal one = new BigDecimal("1.00");
    RegisterRequest register = RegisterRequest.builder("tx").build();
    return Stream.of(
        operation("debit", c -> c.debit(ANY_DEBIT)),
        operation("preauthorize", c -> c.preauthorize(ANY_DEBIT)),
        operation("capture", c -> c.capture(CaptureRequest.of("tx", "ref", one, "EUR"))),
        operation("void", c -> c.voidTransaction(VoidRequest.of("tx", "ref"))),
        operation("refund", c -> c.refund(RefundRequest.of("tx", "ref", one, "EUR"))),
        operation("payout", c -> c.payout(PayoutRequest.toReference("tx", "ref", one, "EUR"))),
        operation(
            "incrementalAuthorization",
            c ->
                c.incrementalAuthorization(
                    IncrementalAuthorizationRequest.of("tx", "ref", one, "EUR"))),
        operation("register", c -> c.register(register)),
        operation("deregister", c -> c.deregister(DeregisterRequest.of("tx", "ref"))),
        operation(
            "startSchedule", c -> c.startSchedule(StartScheduleRequest.builder("reg").build())),
        operation(
            "updateSchedule", c -> c.updateSchedule("sc", UpdateScheduleRequest.ofAmount(one))),
        operation("pauseSchedule", c -> c.pauseSchedule("sc")),
        operation(
            "continueSchedule",
            c -> c.continueSchedule("sc", ContinueScheduleRequest.at("2026-04-14T01:00:00+00:00"))),
        operation("cancelSchedule", c -> c.cancelSchedule("sc")),
        operation("showSchedule", c -> c.showSchedule("sc")),
        operation("statusByUuid", c -> c.statusByUuid("u")),
        operation("statusByMerchantTransactionId", c -> c.statusByMerchantTransactionId("order-1")),
        operation("options", c -> c.options("bankList", OptionsRequest.empty())));
  }

  private static Arguments operation(final String name, final Consumer<BankartClient> call) {
    return Arguments.of(name, call);
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("everyOperation")
  @DisplayName("a server error that states no verdict leaves the outcome unknown")
  void aServerErrorWithoutAVerdictIsUnknown(final String name, final Consumer<BankartClient> call) {
    Map.of(
            503, "{\"message\":\"Service Unavailable\",\"status\":\"503\"}",
            504, "<html>Gateway Time-out</html>")
        .forEach(
            (status, body) -> {
              answerEverythingWith(status, body);
              assertThatExceptionOfType(BankartApiException.class)
                  .as("%s under HTTP %d", name, status)
                  .isThrownBy(() -> call.accept(client()))
                  .satisfies(
                      e -> {
                        assertThat(e.outcomeUnknown()).isTrue();
                        assertThat(e.httpStatus()).isEqualTo(status);
                        assertThat(e.rawBody()).isEqualTo(body);
                      });
            });
  }

  @Test
  @DisplayName("an answer the gateway states under a server error is still that answer")
  void aStatedAnswerUnderAServerErrorIsKept() {
    answerEverythingWith(500, "{\"success\":true,\"uuid\":\"u\",\"returnType\":\"FINISHED\"}");
    assertThat(client().debit(ANY_DEBIT).returnType()).isEqualTo(ReturnType.FINISHED);
    answerEverythingWith(500, Fixtures.load("status-transaction-error.json"));
    assertThat(client().statusByUuid("u").transactionStatus()).isEqualTo("ERROR");
    answerEverythingWith(500, Fixtures.load("schedule-cancelled.json"));
    assertThat(client().cancelSchedule("sc").newStatus()).isEqualTo(ScheduleStatus.CANCELLED);
    answerEverythingWith(500, Fixtures.load("options-error.json"));
    assertThat(client().options("x", OptionsRequest.empty()).success()).isFalse();
  }

  @Test
  @DisplayName("an unknown outcome still carries the code the answer named")
  void anUnknownOutcomeKeepsItsCode() {
    answerEverythingWith(500, "{\"success\":false,\"errorCode\":1000}");

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().debit(ANY_DEBIT))
        .satisfies(
            e -> {
              assertThat(e.outcomeUnknown()).isTrue();
              assertThat(e.errorCode()).isEqualTo(1000);
            });
  }

  @Test
  @DisplayName("a 4xx refusal is known, whatever its body")
  void a4xxRefusalIsKnown() {
    Map.of(401, "Unauthorized", 404, "", 429, "<html>slow down</html>")
        .forEach(
            (status, body) -> {
              answerEverythingWith(status, body);
              assertThatExceptionOfType(BankartApiException.class)
                  .isThrownBy(() -> client().debit(ANY_DEBIT))
                  .satisfies(e -> assertThat(e.outcomeUnknown()).isFalse());
            });
  }

  private void answerEverythingWith(final int status, final String body) {
    gateway.resetAll();
    gateway.stubFor(any(anyUrl()).willReturn(aResponse().withStatus(status).withBody(body)));
  }

  @Test
  void statusByUuidReadsTheDocumentedResponse() {
    gateway.stubFor(
        get(urlEqualTo("/api/v3/status/" + API_KEY + "/getByUuid/7f3c91e2a4d05b8e6c15"))
            .willReturn(
                aResponse().withStatus(200).withBody(Fixtures.load("status-success.json"))));

    StatusResponse status = client().statusByUuid("7f3c91e2a4d05b8e6c15");

    assertThat(status.success()).isTrue();
    assertThat(status.transactionStatus()).isEqualTo("SUCCESS");
    assertThat(status.uuid()).isEqualTo("7f3c91e2a4d05b8e6c15");
    assertThat(status.merchantTransactionId()).isEqualTo("2026-03-14-0001");
    // The status example spells this lowercase where every other example uses upper.
    assertThat(status.transactionType()).isEqualTo(TransactionType.DEBIT);
    assertThat(status.amount()).isEqualByComparingTo("9.99");
    assertThat(status.customer().company()).isEqualTo("Northwind Ltd.");
    // Nested under "creditcardData" here, flat in the notifications. Both must read.
    assertThat(status.cardData().orElseThrow().lastFourDigits()).isEqualTo("4321");
    assertThat(status.extraData()).containsEntry("orderRef", "A-1001");
    assertThat(status.errors()).isEmpty();
  }

  @Test
  void statusRequestsAreSignedToo() {
    gateway.stubFor(
        get(urlEqualTo("/api/v3/status/" + API_KEY + "/getByUuid/u1"))
            .willReturn(aResponse().withStatus(200).withBody("{\"success\":true}")));

    client().statusByUuid("u1");

    assertSignature(onlyRequest(), "GET", "/api/v3/status/" + API_KEY + "/getByUuid/u1");
  }

  @Test
  void statusByMerchantTransactionIdReadsTransactionErrors() {
    gateway.stubFor(
        get(urlEqualTo("/api/v3/status/" + API_KEY + "/getByMerchantTransactionId/2026-03-14-0001"))
            .willReturn(
                aResponse()
                    .withStatus(200)
                    .withBody(Fixtures.load("status-transaction-error.json"))));

    StatusResponse status = client().statusByMerchantTransactionId("2026-03-14-0001");

    assertThat(status.success()).as("the lookup worked").isTrue();
    assertThat(status.transactionStatus()).as("the payment did not").isEqualTo("ERROR");
    assertThat(status.errors()).hasSize(1);
    // The status API names these message/code, not errorMessage/errorCode, and sends code as text.
    assertThat(status.errors().get(0).message()).isEqualTo("The payment was not completed.");
    assertThat(status.errors().get(0).code()).isEqualTo("1234");
    assertThat(status.errors().get(0).adapterCode()).isEqualTo("1000");
  }

  @Test
  @DisplayName("an unknown transaction is error 8001 and throws")
  void statusOfAnUnknownTransaction() {
    gateway.stubFor(
        get(urlEqualTo("/api/v3/status/" + API_KEY + "/getByUuid/nope"))
            .willReturn(
                aResponse()
                    .withStatus(200)
                    .withBody(
                        "{\"success\":false,\"errorMessage\":\"Transaction not found\",\"errorCode\":8001}")));

    assertThatExceptionOfType(BankartApiException.class)
        .isThrownBy(() -> client().statusByUuid("nope"))
        .satisfies(e -> assertThat(e.errorCode()).isEqualTo(8001));
  }

  @Test
  @DisplayName("a merchant transaction ID with URL-unsafe characters is encoded into the path")
  void encodesPathSegments() {
    gateway.stubFor(
        get(urlEqualTo("/api/v3/status/" + API_KEY + "/getByMerchantTransactionId/order%2F42%20b"))
            .willReturn(aResponse().withStatus(200).withBody("{\"success\":true}")));

    StatusResponse status = client().statusByMerchantTransactionId("order/42 b");

    assertThat(status.success()).isTrue();
  }

  @Test
  void transactionExceptionCarriesTheGatewaySResponse() {
    TransactionResponse response =
        new TransactionResponse(
            false,
            "uuid-9",
            "pid",
            ReturnType.ERROR,
            null,
            null,
            null,
            null,
            null,
            "Creditcard",
            null,
            null,
            null,
            java.util.List.of(
                new net.simonovski.payments.bankart.model.TransactionError(
                    "Stolen card", 2016, "declined", "05")));

    BankartTransactionException exception = new BankartTransactionException(response);

    assertThat(exception.uuid()).isEqualTo("uuid-9");
    assertThat(exception.response()).isSameAs(response);
    assertThat(exception.errors()).hasSize(1);
    assertThat(exception.firstError()).isPresent();
    assertThat(exception.firstError().orElseThrow().errorCode()).isEqualTo(2016);
    assertThat(exception.getMessage()).contains("uuid-9").contains("2016").contains("Stolen card");
  }

  @Test
  @DisplayName("an ERROR with no errors array still produces a usable message")
  void transactionExceptionWithoutDetail() {
    TransactionResponse response =
        new TransactionResponse(
            false,
            "uuid-9",
            "pid",
            ReturnType.ERROR,
            null,
            null,
            null,
            null,
            null,
            null,
            null,
            null,
            null,
            null);

    assertThat(new BankartTransactionException(response).getMessage())
        .contains("uuid-9")
        .contains("without a reported error");
  }

  @Test
  void theHierarchyIsRootedInBankartException() {
    assertThat(new BankartApiException("m", 1, 200, "{}")).isInstanceOf(BankartException.class);
    assertThat(new BankartTransportException("m", new java.io.IOException()))
        .isInstanceOf(BankartException.class);
    assertThat(new BankartException("m", new IllegalStateException()).getCause())
        .isInstanceOf(IllegalStateException.class);
  }
}
