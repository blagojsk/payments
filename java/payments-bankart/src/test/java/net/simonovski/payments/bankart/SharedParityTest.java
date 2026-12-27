package net.simonovski.payments.bankart;

import static com.github.tomakehurst.wiremock.client.WireMock.aResponse;
import static com.github.tomakehurst.wiremock.client.WireMock.any;
import static com.github.tomakehurst.wiremock.client.WireMock.anyUrl;
import static com.github.tomakehurst.wiremock.client.WireMock.post;
import static com.github.tomakehurst.wiremock.client.WireMock.urlEqualTo;
import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.assertj.core.api.Assertions.catchThrowable;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.math.BigDecimal;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;
import net.simonovski.payments.InboundWebhook;
import net.simonovski.payments.Money;
import net.simonovski.payments.PaymentIntent;
import net.simonovski.payments.RefundRequest;
import net.simonovski.payments.bankart.model.RedirectResult;
import net.simonovski.payments.bankart.model.Schedule;
import net.simonovski.payments.bankart.model.SchedulePeriodUnit;
import net.simonovski.payments.bankart.model.StartScheduleRequest;
import net.simonovski.payments.bankart.model.UpdateScheduleRequest;
import net.simonovski.payments.bankart.notification.NotificationVerifier;
import net.simonovski.payments.bankart.signing.BodyDigest;
import net.simonovski.payments.event.PaymentEvent;
import net.simonovski.payments.event.PaymentSucceeded;
import net.simonovski.payments.event.UnknownEvent;
import net.simonovski.payments.exception.PaymentDeclinedException;
import net.simonovski.payments.exception.PaymentProviderException;
import net.simonovski.payments.exception.WebhookVerificationException;
import org.junit.jupiter.api.DynamicTest;
import org.junit.jupiter.api.TestFactory;

/**
 * Asserts every case of {@code testdata/bankart/parity.json}, which the Go package asserts too
 * ({@code TestParityCasesSharedWithJava}), so the two languages cannot drift on what a JSON file
 * can state. The signatures in that file come from an independent tool, never from this module.
 */
class SharedParityTest extends GatewayTestBase {

  private static final String SCHEDULE_ID = "SC-7d2f-41a0-9c6e-b815-03fa-5e27";

  private final JsonNode parity = load();
  private final Clock clock =
      Clock.fixed(Instant.parse(parity.get("now").asText()), ZoneOffset.UTC);

  private static JsonNode load() {
    try {
      return new ObjectMapper()
          .readTree(Fixtures.testdata().resolve("bankart").resolve("parity.json").toFile());
    } catch (IOException e) {
      throw new IllegalStateException("parity.json could not be read", e);
    }
  }

  private BankartPaymentProvider provider() {
    return new BankartPaymentProvider(
        client(),
        new NotificationVerifier(SHARED_SECRET, BodyDigest.SHA512, Duration.ofSeconds(60), clock),
        clock);
  }

  private static Stream<JsonNode> cases(final JsonNode array) {
    return array.valueStream();
  }

  @TestFactory
  List<DynamicTest> webhooks() {
    assertThat(parity.get("sharedSecret").asText()).isEqualTo(SHARED_SECRET);
    assertThat(parity.get("contentType").asText()).isEqualTo(CONTENT_TYPE);
    return cases(parity.get("webhooks"))
        .map(
            c ->
                DynamicTest.dynamicTest(
                    c.get("name").asText(),
                    () -> {
                      String date = parity.get("date").asText();
                      Map<String, String> headers = new HashMap<>();
                      headers.put("Content-Type", parity.get("contentType").asText());
                      headers.put("Date", date);
                      headers.put("X-Date", date);
                      headers.put("X-Signature", c.get("signature").asText());
                      c.path("headers")
                          .properties()
                          .forEach(
                              header -> {
                                if (header.getValue().isNull()) {
                                  headers.remove(header.getKey());
                                } else {
                                  headers.put(header.getKey(), header.getValue().asText());
                                }
                              });
                      InboundWebhook webhook =
                          InboundWebhook.post(
                              c.get("body")
                                  .asText()
                                  .getBytes(java.nio.charset.StandardCharsets.UTF_8),
                              parity.get("callbackUri").asText(),
                              headers);
                      JsonNode expect = c.get("expect");
                      if (expect.path("thrown").asText().equals("webhook-verification")) {
                        assertThatThrownBy(() -> provider().handleWebhook(webhook))
                            .isInstanceOf(WebhookVerificationException.class)
                            .satisfies(
                                e -> {
                                  WebhookVerificationException thrown =
                                      (WebhookVerificationException) e;
                                  assertThat(thrown.provider())
                                      .isEqualTo(expect.get("provider").asText());
                                  assertThat(thrown.reason())
                                      .isEqualTo(expect.get("reason").asText());
                                });
                        return;
                      }
                      if (expect.has("thrown")) {
                        assertThatThrownBy(() -> provider().handleWebhook(webhook))
                            .isInstanceOf(PaymentProviderException.class)
                            .isNotInstanceOf(WebhookVerificationException.class)
                            .satisfies(
                                e -> {
                                  PaymentProviderException thrown = (PaymentProviderException) e;
                                  assertThat(thrown.provider())
                                      .isEqualTo(expect.get("provider").asText());
                                  assertThat(thrown.outcomeUnknown())
                                      .isEqualTo(expect.get("outcomeUnknown").asBoolean());
                                });
                        return;
                      }
                      PaymentEvent event = provider().handleWebhook(webhook);
                      if (expect.get("event").asText().equals("UnknownEvent")) {
                        assertThat(event).isInstanceOf(UnknownEvent.class);
                        assertThat(event.eventId()).isEqualTo(expect.get("eventId").asText());
                        return;
                      }
                      assertThat(expect.get("event").asText()).isEqualTo("PaymentSucceeded");
                      PaymentSucceeded succeeded = (PaymentSucceeded) event;
                      assertThat(succeeded.paymentRef())
                          .isEqualTo(expect.get("paymentRef").asText());
                      assertThat(succeeded.amount() == null)
                          .isEqualTo(expect.get("amount").isNull());
                    }))
        .toList();
  }

  @TestFactory
  List<DynamicTest> schedulesRefuseAnAbsentOrUnknownPeriodUnit() {
    return cases(parity.at("/schedules/refusedPeriodUnits"))
        .map(
            c ->
                DynamicTest.dynamicTest(
                    c.get("name").asText(),
                    () -> {
                      SchedulePeriodUnit unit = unit(c.get("periodUnit"));
                      assertThat(c.at("/expect/refused").asText()).isEqualTo("invalid-argument");
                      assertThatThrownBy(
                              () ->
                                  new Schedule(
                                      new BigDecimal("5.00"), "EUR", 1, unit, null, null, null))
                          .isInstanceOfAny(
                              IllegalArgumentException.class, NullPointerException.class)
                          .hasMessageContaining(c.at("/expect/field").asText());
                    }))
        .toList();
  }

  @TestFactory
  List<DynamicTest> aScheduleChangeNeverSendsAnAbsentOrUnknownPeriodUnit() {
    return cases(parity.at("/schedules/changes"))
        .map(
            c ->
                DynamicTest.dynamicTest(
                    c.get("name").asText(),
                    () -> {
                      gateway.resetAll();
                      JsonNode fields = c.get("request");
                      SchedulePeriodUnit unit = unit(c.get("periodUnit"));
                      BigDecimal amount = new BigDecimal(fields.get("amount").asText());
                      String currency = fields.get("currency").asText();
                      int length = fields.get("periodLength").asInt();
                      if (c.get("operation").asText().equals("start")) {
                        stub(schedulePath("start"), Fixtures.load("schedule-start-success.json"));
                        client()
                            .startSchedule(
                                new StartScheduleRequest(
                                    fields.get("registrationUuid").asText(),
                                    amount,
                                    currency,
                                    length,
                                    unit,
                                    null,
                                    null,
                                    null));
                      } else {
                        stub(
                            schedulePath(SCHEDULE_ID + "/update"),
                            Fixtures.load("schedule-start-success.json"));
                        client()
                            .updateSchedule(
                                SCHEDULE_ID,
                                new UpdateScheduleRequest(
                                    null, amount, currency, length, unit, null, null, null));
                      }
                      assertThat(onlyRequest().getBodyAsString())
                          .isEqualTo(c.get("expectBody").asText());
                    }))
        .toList();
  }

  @TestFactory
  List<DynamicTest> aRedirectResultRefusesABlankUrl() {
    return cases(parity.at("/redirects/blankUrls"))
        .map(
            c ->
                DynamicTest.dynamicTest(
                    c.get("name").asText(),
                    () -> {
                      assertThat(c.at("/expect/refused").asText()).isEqualTo("invalid-argument");
                      assertThatThrownBy(
                              () ->
                                  new RedirectResult(
                                      c.get("redirectUrl").asText(), null, null, null, null))
                          .isInstanceOf(IllegalArgumentException.class)
                          .hasMessageContaining(c.at("/expect/field").asText());
                    }))
        .toList();
  }

  @TestFactory
  List<DynamicTest> aRedirectAnswerWithABlankUrlIsAProviderErrorAtStartCheckout() {
    return cases(parity.at("/redirects/checkouts"))
        .map(
            c ->
                DynamicTest.dynamicTest(
                    c.get("name").asText(),
                    () -> {
                      gateway.resetAll();
                      stubTransaction(
                          "debit",
                          "{\"success\":true,\"uuid\":\"u\",\"returnType\":\"REDIRECT\","
                              + "\"redirectUrl\":\""
                              + c.get("redirectUrl").asText()
                              + "\"}");
                      assertThat(c.at("/expect/thrown").asText()).isEqualTo("provider-error");
                      assertThatThrownBy(
                              () ->
                                  provider()
                                      .startCheckout(
                                          PaymentIntent.builder("order-1")
                                              .amount(Money.of("9.99", "EUR"))
                                              .build()))
                          .isInstanceOf(PaymentProviderException.class)
                          .satisfies(
                              e ->
                                  assertThat(((PaymentProviderException) e).outcomeUnknown())
                                      .isEqualTo(c.at("/expect/outcomeUnknown").asBoolean()));
                    }))
        .toList();
  }

  @TestFactory
  List<DynamicTest> aServerErrorIsAVerdictOnlyWhenTheGatewayStatesOne() {
    return cases(parity.get("serverErrors"))
        .flatMap(
            c ->
                cases(c.get("operations"))
                    .map(
                        operation ->
                            DynamicTest.dynamicTest(
                                operation.asText() + ": " + c.get("name").asText(),
                                () -> assertServerError(operation.asText(), c))))
        .toList();
  }

  private void assertServerError(final String operation, final JsonNode c) {
    gateway.resetAll();
    gateway.stubFor(
        any(anyUrl())
            .willReturn(
                aResponse().withStatus(c.get("status").asInt()).withBody(c.get("body").asText())));
    JsonNode expect = c.get("expect");
    String code = expect.get("code").asText();
    Throwable thrown = catchThrowable(() -> call(operation));
    if (expect.get("thrown").asText().equals("declined")) {
      assertThat(thrown)
          .isInstanceOfSatisfying(
              PaymentDeclinedException.class, e -> assertThat(e.declineCode()).isEqualTo(code));
    } else {
      assertThat(expect.get("thrown").asText()).isEqualTo("provider-error");
      assertThat(thrown)
          .isInstanceOfSatisfying(
              PaymentProviderException.class,
              e -> {
                assertThat(e.outcomeUnknown()).isEqualTo(expect.get("outcomeUnknown").asBoolean());
                assertThat(e.code()).isEqualTo(code.isEmpty() ? null : code);
              });
    }
    onlyRequest();
  }

  private Object call(final String operation) {
    return switch (operation) {
      case "checkout" ->
          provider()
              .startCheckout(
                  PaymentIntent.builder("order-1").amount(Money.of("9.99", "EUR")).build());
      case "refund" ->
          provider()
              .refund(
                  RefundRequest.partial("ref", Money.of("1.00", "EUR"))
                      .withMerchantReference("refund-1"));
      case "cancel" -> provider().cancelSubscription(SCHEDULE_ID, false);
      case "reconcile" -> provider().reconcile(SCHEDULE_ID);
      default -> throw new IllegalStateException("unknown operation " + operation);
    };
  }

  private static SchedulePeriodUnit unit(final JsonNode node) {
    return node.isNull() ? null : SchedulePeriodUnit.valueOf(node.asText());
  }

  private static String schedulePath(final String suffix) {
    return "/api/v3/schedule/" + API_KEY + "/" + suffix;
  }

  private void stub(final String path, final String body) {
    gateway.stubFor(
        post(urlEqualTo(path))
            .willReturn(
                aResponse()
                    .withStatus(200)
                    .withHeader("Content-Type", "application/json")
                    .withBody(body)));
  }
}
