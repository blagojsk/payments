package net.simonovski.payments.bankart.internal;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatExceptionOfType;
import static org.assertj.core.api.Assertions.assertThatIllegalArgumentException;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.math.BigDecimal;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;
import net.simonovski.payments.bankart.internal.Json.ShapeException;
import net.simonovski.payments.bankart.internal.Json.SyntaxException;
import net.simonovski.payments.bankart.model.CaptureRequest;
import net.simonovski.payments.bankart.model.CardData;
import net.simonovski.payments.bankart.model.ContinueScheduleRequest;
import net.simonovski.payments.bankart.model.Customer;
import net.simonovski.payments.bankart.model.DeregisterRequest;
import net.simonovski.payments.bankart.model.IbanData;
import net.simonovski.payments.bankart.model.IncrementalAuthorizationRequest;
import net.simonovski.payments.bankart.model.Option;
import net.simonovski.payments.bankart.model.OptionsRequest;
import net.simonovski.payments.bankart.model.OptionsResponse;
import net.simonovski.payments.bankart.model.PayByLink;
import net.simonovski.payments.bankart.model.PaymentData;
import net.simonovski.payments.bankart.model.PaymentRequest;
import net.simonovski.payments.bankart.model.PayoutRequest;
import net.simonovski.payments.bankart.model.RedirectType;
import net.simonovski.payments.bankart.model.RefundRequest;
import net.simonovski.payments.bankart.model.RegisterRequest;
import net.simonovski.payments.bankart.model.ReturnData;
import net.simonovski.payments.bankart.model.ReturnIbanData;
import net.simonovski.payments.bankart.model.ReturnPhoneData;
import net.simonovski.payments.bankart.model.ReturnType;
import net.simonovski.payments.bankart.model.ReturnWalletData;
import net.simonovski.payments.bankart.model.Schedule;
import net.simonovski.payments.bankart.model.SchedulePeriodUnit;
import net.simonovski.payments.bankart.model.ScheduleResponse;
import net.simonovski.payments.bankart.model.ScheduleStatus;
import net.simonovski.payments.bankart.model.StartScheduleRequest;
import net.simonovski.payments.bankart.model.StatusResponse;
import net.simonovski.payments.bankart.model.ThreeDSecureData;
import net.simonovski.payments.bankart.model.ThreeDSecureMode;
import net.simonovski.payments.bankart.model.TokenType;
import net.simonovski.payments.bankart.model.TransactionIndicator;
import net.simonovski.payments.bankart.model.TransactionResponse;
import net.simonovski.payments.bankart.model.TransactionType;
import net.simonovski.payments.bankart.model.UpdateScheduleRequest;
import net.simonovski.payments.bankart.model.VoidRequest;
import net.simonovski.payments.bankart.notification.Notification;
import net.simonovski.payments.bankart.notification.NotificationResult;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;

/**
 * The record-to-wire mapping, asserted on the bytes. Expected JSON is written out by hand, so a
 * field renamed or reordered in {@link Codec} fails here instead of passing on a round trip through
 * itself.
 */
class CodecTest {

  private static final ObjectMapper JACKSON = new ObjectMapper();

  private static JsonNode tree(final String json) {
    try {
      return JACKSON.readTree(json);
    } catch (Exception e) {
      throw new AssertionError("not valid JSON: " + json, e);
    }
  }

  private static final BigDecimal FIVE = new BigDecimal("5.00");
  private static final Map<String, String> EXTRA = Map.of("k", "v");

  @Nested
  class WritingRequests {

    @Test
    void paymentWithEveryFieldInRecordOrder() {
      final PaymentRequest request =
          new PaymentRequest(
              "tx-1",
              new BigDecimal("10.00"),
              "EUR",
              new BigDecimal("0.50"),
              "30",
              "a1",
              "a2",
              EXTRA,
              "meta",
              "ref-uuid",
              "https://s",
              "https://c",
              "https://e",
              "https://cb",
              "tok",
              "desc",
              true,
              TransactionIndicator.CARDONFILE_MERCHANT_INITIATED,
              Customer.builder().firstName("Ada").build(),
              ThreeDSecureData.of(ThreeDSecureMode.MANDATORY),
              Schedule.every(1, SchedulePeriodUnit.MONTH, FIVE, "EUR"),
              PayByLink.byEmail(30),
              "en",
              false);

      assertThat(Codec.write(request))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx-1\",\"amount\":\"10.00\",\"currency\":\"EUR\","
                  + "\"surchargeAmount\":\"0.50\",\"captureInMinutes\":\"30\",\"additionalId1\":\"a1\","
                  + "\"additionalId2\":\"a2\",\"extraData\":{\"k\":\"v\"},\"merchantMetaData\":\"meta\","
                  + "\"referenceUuid\":\"ref-uuid\",\"successUrl\":\"https://s\",\"cancelUrl\":\"https://c\","
                  + "\"errorUrl\":\"https://e\",\"callbackUrl\":\"https://cb\",\"transactionToken\":\"tok\","
                  + "\"description\":\"desc\",\"withRegister\":true,"
                  + "\"transactionIndicator\":\"CARDONFILE-MERCHANT-INITIATED\","
                  + "\"customer\":{\"firstName\":\"Ada\"},"
                  + "\"threeDSecureData\":{\"3dsecure\":\"MANDATORY\"},"
                  + "\"schedule\":{\"amount\":\"5.00\",\"currency\":\"EUR\",\"periodLength\":1,"
                  + "\"periodUnit\":\"MONTH\"},"
                  + "\"payByLink\":{\"sendByEmail\":true,\"expirationInMinute\":30},"
                  + "\"language\":\"en\",\"includeTracing\":false}");
    }

    @Test
    void paymentWithOnlyTheMandatoryFieldsOmitsEverythingElse() {
      assertThat(Codec.write(PaymentRequest.builder("tx-1", new BigDecimal("9.99"), "EUR").build()))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx-1\",\"amount\":\"9.99\",\"currency\":\"EUR\"}");
    }

    @Test
    void capture() {
      assertThat(
              Codec.write(
                  new CaptureRequest("tx", "ref", FIVE, "EUR", "a1", "a2", EXTRA, "meta", "desc")))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx\",\"referenceUuid\":\"ref\",\"amount\":\"5.00\","
                  + "\"currency\":\"EUR\",\"additionalId1\":\"a1\",\"additionalId2\":\"a2\","
                  + "\"extraData\":{\"k\":\"v\"},\"merchantMetaData\":\"meta\",\"description\":\"desc\"}");
      assertThat(Codec.write(CaptureRequest.of("tx", "ref", FIVE, "EUR")))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx\",\"referenceUuid\":\"ref\",\"amount\":\"5.00\","
                  + "\"currency\":\"EUR\"}");
    }

    @Test
    void voidRequest() {
      assertThat(Codec.write(new VoidRequest("tx", "ref", FIVE, "EUR", "a1", "a2", EXTRA, "meta")))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx\",\"referenceUuid\":\"ref\",\"amount\":\"5.00\","
                  + "\"currency\":\"EUR\",\"additionalId1\":\"a1\",\"additionalId2\":\"a2\","
                  + "\"extraData\":{\"k\":\"v\"},\"merchantMetaData\":\"meta\"}");
      assertThat(Codec.write(VoidRequest.of("tx", "ref")))
          .isEqualTo("{\"merchantTransactionId\":\"tx\",\"referenceUuid\":\"ref\"}");
    }

    @Test
    void refund() {
      assertThat(
              Codec.write(
                  new RefundRequest(
                      "tx",
                      "ref",
                      FIVE,
                      "EUR",
                      "a1",
                      "a2",
                      EXTRA,
                      "meta",
                      "https://cb",
                      "tok",
                      "desc")))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx\",\"referenceUuid\":\"ref\",\"amount\":\"5.00\","
                  + "\"currency\":\"EUR\",\"additionalId1\":\"a1\",\"additionalId2\":\"a2\","
                  + "\"extraData\":{\"k\":\"v\"},\"merchantMetaData\":\"meta\","
                  + "\"callbackUrl\":\"https://cb\",\"transactionToken\":\"tok\",\"description\":\"desc\"}");
    }

    @Test
    void payout() {
      assertThat(
              Codec.write(
                  new PayoutRequest(
                      "tx",
                      FIVE,
                      "EUR",
                      "ref",
                      "tok",
                      "a1",
                      "a2",
                      EXTRA,
                      "meta",
                      "https://cb",
                      "desc",
                      Customer.builder().lastName("L").build(),
                      PayByLink.withoutEmail(10))))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx\",\"amount\":\"5.00\",\"currency\":\"EUR\","
                  + "\"referenceUuid\":\"ref\",\"transactionToken\":\"tok\",\"additionalId1\":\"a1\","
                  + "\"additionalId2\":\"a2\",\"extraData\":{\"k\":\"v\"},\"merchantMetaData\":\"meta\","
                  + "\"callbackUrl\":\"https://cb\",\"description\":\"desc\","
                  + "\"customer\":{\"lastName\":\"L\"},"
                  + "\"payByLink\":{\"sendByEmail\":false,\"expirationInMinute\":10}}");
    }

    @Test
    void register() {
      assertThat(
              Codec.write(
                  new RegisterRequest(
                      "tx",
                      "a1",
                      "a2",
                      EXTRA,
                      "meta",
                      "https://s",
                      "https://c",
                      "https://e",
                      "https://cb",
                      "tok",
                      "desc",
                      Customer.builder().email("a@b.c").build(),
                      ThreeDSecureData.of(ThreeDSecureMode.OFF),
                      Schedule.every(2, SchedulePeriodUnit.WEEK, FIVE, "EUR"),
                      PayByLink.byEmail(5),
                      "de")))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx\",\"additionalId1\":\"a1\",\"additionalId2\":\"a2\","
                  + "\"extraData\":{\"k\":\"v\"},\"merchantMetaData\":\"meta\",\"successUrl\":\"https://s\","
                  + "\"cancelUrl\":\"https://c\",\"errorUrl\":\"https://e\",\"callbackUrl\":\"https://cb\","
                  + "\"transactionToken\":\"tok\",\"description\":\"desc\","
                  + "\"customer\":{\"email\":\"a@b.c\"},\"threeDSecureData\":{\"3dsecure\":\"OFF\"},"
                  + "\"schedule\":{\"amount\":\"5.00\",\"currency\":\"EUR\",\"periodLength\":2,"
                  + "\"periodUnit\":\"WEEK\"},"
                  + "\"payByLink\":{\"sendByEmail\":true,\"expirationInMinute\":5},\"language\":\"de\"}");
    }

    @Test
    void deregister() {
      assertThat(
              Codec.write(
                  new DeregisterRequest("tx", "ref", TokenType.NT, "a1", "a2", EXTRA, "meta")))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx\",\"referenceUuid\":\"ref\",\"tokenType\":\"NT\","
                  + "\"additionalId1\":\"a1\",\"additionalId2\":\"a2\",\"extraData\":{\"k\":\"v\"},"
                  + "\"merchantMetaData\":\"meta\"}");
      assertThat(Codec.write(DeregisterRequest.of("tx", "ref")))
          .isEqualTo("{\"merchantTransactionId\":\"tx\",\"referenceUuid\":\"ref\"}");
    }

    @Test
    void incrementalAuthorization() {
      assertThat(
              Codec.write(
                  new IncrementalAuthorizationRequest(
                      "tx",
                      "ref",
                      FIVE,
                      "EUR",
                      "a1",
                      "a2",
                      "lifecycle",
                      EXTRA,
                      "meta",
                      "https://s",
                      "https://c",
                      "https://e",
                      "https://cb",
                      "desc",
                      TransactionIndicator.RECURRING,
                      "fr")))
          .isEqualTo(
              "{\"merchantTransactionId\":\"tx\",\"referenceUuid\":\"ref\",\"amount\":\"5.00\","
                  + "\"currency\":\"EUR\",\"additionalId1\":\"a1\",\"additionalId2\":\"a2\","
                  + "\"referenceSchemeLifecycleIdentifier\":\"lifecycle\",\"extraData\":{\"k\":\"v\"},"
                  + "\"merchantMetaData\":\"meta\",\"successUrl\":\"https://s\",\"cancelUrl\":\"https://c\","
                  + "\"errorUrl\":\"https://e\",\"callbackUrl\":\"https://cb\",\"description\":\"desc\","
                  + "\"transactionIndicator\":\"RECURRING\",\"language\":\"fr\"}");
    }

    @Test
    void startAndUpdateScheduleShareOneShape() {
      final String expected =
          "{\"registrationUuid\":\"reg\",\"amount\":\"5.00\",\"currency\":\"EUR\","
              + "\"periodLength\":3,\"periodUnit\":\"YEAR\",\"startDateTime\":\"2030-01-01 00:00:00 UTC\","
              + "\"merchantMetaData\":\"meta\",\"callbackUrl\":\"https://cb\"}";

      assertThat(
              Codec.write(
                  new StartScheduleRequest(
                      "reg",
                      FIVE,
                      "EUR",
                      3,
                      SchedulePeriodUnit.YEAR,
                      "2030-01-01 00:00:00 UTC",
                      "meta",
                      "https://cb")))
          .isEqualTo(expected);
      assertThat(
              Codec.write(
                  new UpdateScheduleRequest(
                      "reg",
                      FIVE,
                      "EUR",
                      3,
                      SchedulePeriodUnit.YEAR,
                      "2030-01-01 00:00:00 UTC",
                      "meta",
                      "https://cb")))
          .isEqualTo(expected);
    }

    @Test
    void updateScheduleOmitsWhatIsNotChanged() {
      assertThat(Codec.write(UpdateScheduleRequest.ofAmount(new BigDecimal("7.50"))))
          .isEqualTo("{\"amount\":\"7.50\"}");
      assertThat(
              Codec.write(
                  new StartScheduleRequest("reg", null, null, null, null, null, null, null)))
          .isEqualTo("{\"registrationUuid\":\"reg\"}");
    }

    @Test
    void continueSchedule() {
      assertThat(Codec.write(ContinueScheduleRequest.at("2030-02-02 10:00:00 UTC")))
          .isEqualTo("{\"continueDateTime\":\"2030-02-02 10:00:00 UTC\"}");
    }

    @Test
    void optionsParametersKeepTheirJsonTypes() {
      final Map<String, Object> parameters = new LinkedHashMap<>();
      parameters.put("country", "SI");
      parameters.put("amount", new BigDecimal("1E+3"));
      parameters.put("flag", true);
      parameters.put("ids", List.of(1, 2));
      parameters.put("skipped", null);

      assertThat(Codec.write(OptionsRequest.of(parameters)))
          .isEqualTo(
              "{\"parameters\":{\"country\":\"SI\",\"amount\":1000,\"flag\":true,\"ids\":[1,2]}}");
      assertThat(
              tree(Codec.write(OptionsRequest.of(parameters)))
                  .at("/parameters/amount")
                  .decimalValue())
          .isEqualByComparingTo("1000");
    }

    @Test
    void optionsWithNoParametersWritesAnEmptyObject() {
      assertThat(Codec.write(OptionsRequest.empty())).isEqualTo("{\"parameters\":{}}");
      assertThat(Codec.write(new OptionsRequest(null))).isEqualTo("{}");
    }

    @Test
    @DisplayName("an amount is a decimal string at the scale it was given, never scientific")
    void amountsAreStrings() {
      assertThat(Codec.write(CaptureRequest.of("tx", "ref", new BigDecimal("1E+2"), "EUR")))
          .contains("\"amount\":\"100\"");
      assertThat(Codec.write(CaptureRequest.of("tx", "ref", new BigDecimal("0.100"), "EUR")))
          .contains("\"amount\":\"0.100\"");
    }

    @Test
    void textIsEscapedOnTheWire() {
      final String json = Codec.write(CaptureRequest.of("tx\"1", "ref\\", FIVE, "EUR"));
      assertThat(tree(json).get("merchantTransactionId").asText()).isEqualTo("tx\"1");
      assertThat(tree(json).get("referenceUuid").asText()).isEqualTo("ref\\");
    }

    @Test
    void refusesAnythingThatIsNotARequest() {
      assertThatIllegalArgumentException()
          .isThrownBy(() -> Codec.write("a string"))
          .withMessage("not a request: java.lang.String");
      assertThatIllegalArgumentException()
          .isThrownBy(() -> Codec.write(Map.of()))
          .withMessageContaining("not a request");
      assertThatIllegalArgumentException()
          .isThrownBy(() -> Codec.write(new Option("k", "v")))
          .withMessageContaining("net.simonovski.payments.bankart.model.Option");
    }
  }

  @Nested
  class WritingValueTypes {

    @Test
    void customerWithEveryField() {
      final Customer customer =
          Customer.builder()
              .identification("id")
              .firstName("Ada")
              .lastName("Lovelace")
              .birthDate("1815-12-10")
              .gender("F")
              .billingAddress1("b1")
              .billingAddress2("b2")
              .billingCity("bc")
              .billingPostcode("bp")
              .billingState("bs")
              .billingCountry("GB")
              .billingPhone("bph")
              .shippingFirstName("sf")
              .shippingLastName("sl")
              .shippingCompany("sco")
              .shippingAddress1("s1")
              .shippingAddress2("s2")
              .shippingCity("sc")
              .shippingPostcode("sp")
              .shippingState("ss")
              .shippingCountry("DE")
              .shippingPhone("sph")
              .company("co")
              .email("ada@example.com")
              .emailVerified(true)
              .ipAddress("10.0.0.1")
              .nationalId("nid")
              .extraData(EXTRA)
              .paymentData(PaymentData.ofIban(new IbanData("DE89", "COBA", "M-1", "2020-01-31")))
              .build();

      assertThat(Codec.write(customer))
          .isEqualTo(
              "{\"identification\":\"id\",\"firstName\":\"Ada\",\"lastName\":\"Lovelace\","
                  + "\"birthDate\":\"1815-12-10\",\"gender\":\"F\",\"billingAddress1\":\"b1\","
                  + "\"billingAddress2\":\"b2\",\"billingCity\":\"bc\",\"billingPostcode\":\"bp\","
                  + "\"billingState\":\"bs\",\"billingCountry\":\"GB\",\"billingPhone\":\"bph\","
                  + "\"shippingFirstName\":\"sf\",\"shippingLastName\":\"sl\",\"shippingCompany\":\"sco\","
                  + "\"shippingAddress1\":\"s1\",\"shippingAddress2\":\"s2\",\"shippingCity\":\"sc\","
                  + "\"shippingPostcode\":\"sp\",\"shippingState\":\"ss\",\"shippingCountry\":\"DE\","
                  + "\"shippingPhone\":\"sph\",\"company\":\"co\",\"email\":\"ada@example.com\","
                  + "\"emailVerified\":true,\"ipAddress\":\"10.0.0.1\",\"nationalId\":\"nid\","
                  + "\"extraData\":{\"k\":\"v\"},"
                  + "\"paymentData\":{\"ibanData\":{\"iban\":\"DE89\",\"bic\":\"COBA\","
                  + "\"mandateId\":\"M-1\",\"mandateDate\":\"2020-01-31\"}}}");
    }

    @Test
    void emptyCustomerIsAnEmptyObject() {
      assertThat(Codec.write(Customer.builder().build())).isEqualTo("{}");
    }

    @Test
    void threeDSecure() {
      assertThat(
              Codec.write(
                  new ThreeDSecureData(
                      ThreeDSecureMode.OPTIONAL,
                      "scheme",
                      "channel",
                      "indicator",
                      "method",
                      "2020-01-01 00:00:00 UTC")))
          .isEqualTo(
              "{\"3dsecure\":\"OPTIONAL\",\"schemeId\":\"scheme\",\"channel\":\"channel\","
                  + "\"authenticationIndicator\":\"indicator\",\"cardholderAuthenticationMethod\":\"method\","
                  + "\"cardholderAuthenticationDateTime\":\"2020-01-01 00:00:00 UTC\"}");
      assertThat(Codec.write(ThreeDSecureData.of(ThreeDSecureMode.OFF)))
          .isEqualTo("{\"3dsecure\":\"OFF\"}");
      assertThat(Codec.write(new ThreeDSecureData(null, null, null, null, null, null)))
          .isEqualTo("{}");
    }

    @Test
    void schedule() {
      assertThat(
              Codec.write(
                  Schedule.every(1, SchedulePeriodUnit.DAY, new BigDecimal("9.99"), "EUR")
                      .startingAt("2030-01-01 00:00:00 UTC")
                      .withMerchantMetaData("m")
                      .withCallbackUrl("https://cb")))
          .isEqualTo(
              "{\"amount\":\"9.99\",\"currency\":\"EUR\",\"periodLength\":1,\"periodUnit\":\"DAY\","
                  + "\"startDateTime\":\"2030-01-01 00:00:00 UTC\",\"merchantMetaData\":\"m\","
                  + "\"callbackUrl\":\"https://cb\"}");
      assertThat(Codec.write(Schedule.every(0, SchedulePeriodUnit.MONTH, BigDecimal.ONE, "USD")))
          .isEqualTo(
              "{\"amount\":\"1\",\"currency\":\"USD\",\"periodLength\":0,\"periodUnit\":\"MONTH\"}");
    }

    @Test
    void payByLink() {
      assertThat(Codec.write(PayByLink.byEmail(30)))
          .isEqualTo("{\"sendByEmail\":true,\"expirationInMinute\":30}");
      assertThat(Codec.write(PayByLink.withoutEmail(null))).isEqualTo("{\"sendByEmail\":false}");
      assertThat(Codec.write(new PayByLink(null, null))).isEqualTo("{}");
    }

    @Test
    void paymentData() {
      assertThat(Codec.write(PaymentData.ofIban(new IbanData("DE89", null, null, null))))
          .isEqualTo("{\"ibanData\":{\"iban\":\"DE89\"}}");
      assertThat(Codec.write(new PaymentData(null))).isEqualTo("{}");
    }

    @Test
    void ibanData() {
      assertThat(Codec.write(new IbanData("DE89", "COBA", "M-1", "2020-01-31")))
          .isEqualTo(
              "{\"iban\":\"DE89\",\"bic\":\"COBA\",\"mandateId\":\"M-1\",\"mandateDate\":\"2020-01-31\"}");
      assertThat(Codec.write(new IbanData(null, null, null, null))).isEqualTo("{}");
    }
  }

  @Nested
  class ReadingResponses {

    @Test
    void readsATransactionResponseWithEveryField() {
      final TransactionResponse response =
          Codec.read(
              """
                    {"success":true,"uuid":"u1","purchaseId":"p1","returnType":"REDIRECT","redirectType":"3ds",
                     "redirectUrl":"https://r","redirectQRCode":"qr","htmlContent":"<b>","paymentDescriptor":"desc",
                     "paymentMethod":"Creditcard",
                     "returnData":{"_TYPE":"cardData","type":"visa","lastFourDigits":"1111"},
                     "scheduleData":{"scheduleId":"s1","scheduleStatus":"ACTIVE","scheduledAt":"2020-01-01",
                                     "merchantMetaData":"m"},
                     "extraData":{"remainingAmount":"5.00","n":1,"l":[true]},
                     "errors":[{"errorMessage":"bad","errorCode":"2016","adapterMessage":"am","adapterCode":"ac"},
                               {"errorMessage":"no code"}],
                     "someFieldAddedLater":{"anything":[1,2]}}""",
              TransactionResponse.class);

      assertThat(response.success()).isTrue();
      assertThat(response.uuid()).isEqualTo("u1");
      assertThat(response.purchaseId()).isEqualTo("p1");
      assertThat(response.returnType()).isEqualTo(ReturnType.REDIRECT);
      assertThat(response.redirectType()).isEqualTo(RedirectType.THREE_DS);
      assertThat(response.redirectUrl()).isEqualTo("https://r");
      assertThat(response.redirectQRCode()).isEqualTo("qr");
      assertThat(response.htmlContent()).isEqualTo("<b>");
      assertThat(response.paymentDescriptor()).isEqualTo("desc");
      assertThat(response.paymentMethod()).isEqualTo("Creditcard");
      assertThat(response.cardData())
          .hasValueSatisfying(card -> assertThat(card.lastFourDigits()).isEqualTo("1111"));
      assertThat(response.scheduleData().scheduleStatus()).isEqualTo(ScheduleStatus.ACTIVE);
      assertThat(response.scheduleData().scheduleId()).isEqualTo("s1");
      assertThat(response.remainingAmount()).contains("5.00");
      assertThat(response.extraData())
          .containsEntry("n", BigDecimal.ONE)
          .containsEntry("l", List.of(true));
      assertThat(response.errors()).hasSize(2);
      assertThat(response.errors().get(0).errorCode()).isEqualTo(2016);
      assertThat(response.errors().get(0).adapterCode()).isEqualTo("ac");
      assertThat(response.errors().get(1).errorCode()).isZero();
      assertThat(response.errors().get(1).errorMessage()).isEqualTo("no code");
    }

    @Test
    void anEmptyObjectIsAnUnsuccessfulResponseWithNothingInIt() {
      final TransactionResponse response = Codec.read("{}", TransactionResponse.class);

      assertThat(response.success()).isFalse();
      assertThat(response.uuid()).isNull();
      assertThat(response.returnType()).isNull();
      assertThat(response.returnData()).isNull();
      assertThat(response.scheduleData()).isNull();
      assertThat(response.extraData()).isNull();
      assertThat(response.errors()).isEmpty();
    }

    @Test
    void anUnknownEnumValueIsUnknownRatherThanAFailure() {
      final TransactionResponse response =
          Codec.read(
              "{\"returnType\":\"SOMETHING_NEW\",\"redirectType\":\"hologram\"}",
              TransactionResponse.class);

      assertThat(response.returnType()).isEqualTo(ReturnType.UNKNOWN);
      assertThat(response.redirectType()).isEqualTo(RedirectType.UNKNOWN);
    }

    @Test
    void readsAStatusResponseWithEveryField() {
      final StatusResponse response =
          Codec.read(
              """
                    {"success":true,"transactionStatus":"SUCCESS","uuid":"u","referenceUuid":"r",
                     "merchantTransactionId":"m","purchaseId":"p","transactionType":"DEBIT","paymentMethod":"Visa",
                     "amount":"10.50","currency":"EUR",
                     "customer":{"firstName":"Ada","emailVerified":"false",
                                 "extraData":{"a":1,"b":"x","c":true},
                                 "paymentData":{"ibanData":{"iban":"DE00","bic":"B","mandateId":"M",
                                                            "mandateDate":"D"}}},
                     "returnData":{"creditcardData":{"type":"visa","lastFourDigits":"1111"}},
                     "schedules":{"abc":{"scheduleId":"s1","scheduleStatus":"PAUSED"},
                                  "def":{"scheduleId":"s2","scheduleStatus":"CREATE-PENDING"}},
                     "payByLinkData":{"expiresAt":"E","cancelUrl":"C"},
                     "extraData":{"x":1},"merchantMetaData":"mm",
                     "errors":[{"message":"m","code":2016,"adapterMessage":"am","adapterCode":"ac"}]}""",
              StatusResponse.class);

      assertThat(response.success()).isTrue();
      assertThat(response.transactionStatus()).isEqualTo("SUCCESS");
      assertThat(response.uuid()).isEqualTo("u");
      assertThat(response.referenceUuid()).isEqualTo("r");
      assertThat(response.merchantTransactionId()).isEqualTo("m");
      assertThat(response.purchaseId()).isEqualTo("p");
      assertThat(response.transactionType()).isEqualTo(TransactionType.DEBIT);
      assertThat(response.paymentMethod()).isEqualTo("Visa");
      assertThat(response.amount()).isEqualTo(new BigDecimal("10.50"));
      assertThat(response.currency()).isEqualTo("EUR");
      assertThat(response.customer().firstName()).isEqualTo("Ada");
      assertThat(response.customer().emailVerified()).isFalse();
      assertThat(response.customer().extraData())
          .containsOnly(Map.entry("a", "1"), Map.entry("b", "x"), Map.entry("c", "true"));
      assertThat(response.customer().paymentData().ibanData())
          .isEqualTo(new IbanData("DE00", "B", "M", "D"));
      assertThat(response.cardData())
          .hasValueSatisfying(
              card -> {
                assertThat(card.type()).isEqualTo("creditcardData");
                assertThat(card.brand()).isEqualTo("visa");
              });
      assertThat(response.schedules()).containsOnlyKeys("abc", "def");
      assertThat(response.schedules().get("def").scheduleStatus())
          .isEqualTo(ScheduleStatus.CREATE_PENDING);
      assertThat(response.payByLinkData().expiresAt()).isEqualTo("E");
      assertThat(response.payByLinkData().cancelUrl()).isEqualTo("C");
      assertThat(response.extraData()).containsEntry("x", BigDecimal.ONE);
      assertThat(response.merchantMetaData()).isEqualTo("mm");
      assertThat(response.errors()).hasSize(1);
      assertThat(response.errors().get(0).code()).isEqualTo("2016");
      assertThat(response.errors().get(0).message()).isEqualTo("m");
    }

    @Test
    void aCustomerWithoutPaymentDataOrWithEmptyPaymentData() {
      final StatusResponse bare =
          Codec.read("{\"customer\":{\"paymentData\":{}}}", StatusResponse.class);
      final StatusResponse none = Codec.read("{\"customer\":{}}", StatusResponse.class);

      assertThat(bare.customer().paymentData().ibanData()).isNull();
      assertThat(none.customer().paymentData()).isNull();
      assertThat(none.customer().emailVerified()).isNull();
      assertThat(none.customer().extraData()).isNull();
    }

    @Test
    void aStatusResponseWithNoSchedulesOrErrorsHasEmptyCollections() {
      final StatusResponse response = Codec.read("{\"success\":false}", StatusResponse.class);

      assertThat(response.schedules()).isEmpty();
      assertThat(response.errors()).isEmpty();
      assertThat(response.customer()).isNull();
      assertThat(response.payByLinkData()).isNull();
    }

    @Test
    void readsAScheduleResponse() {
      final ScheduleResponse response =
          Codec.read(
              """
                    {"success":true,"scheduleId":"s","registrationId":"rid","registrationUuid":"ruuid",
                     "oldStatus":"ACTIVE","newStatus":"CANCELLED","scheduledAt":"2030-01-01",
                     "merchantMetaData":"mm","errorMessage":"em","errorCode":"5"}""",
              ScheduleResponse.class);

      assertThat(response.success()).isTrue();
      assertThat(response.scheduleId()).isEqualTo("s");
      assertThat(response.registrationId()).isEqualTo("rid");
      assertThat(response.registrationUuid()).isEqualTo("ruuid");
      assertThat(response.registration()).contains("ruuid");
      assertThat(response.oldStatus()).isEqualTo(ScheduleStatus.ACTIVE);
      assertThat(response.newStatus()).isEqualTo(ScheduleStatus.CANCELLED);
      assertThat(response.scheduledAt()).isEqualTo("2030-01-01");
      assertThat(response.merchantMetaData()).isEqualTo("mm");
      assertThat(response.errorMessage()).isEqualTo("em");
      assertThat(response.errorCode()).isEqualTo(5);
    }

    @Test
    void aScheduleResponseNamingOnlyTheSchemaFieldFallsBackToIt() {
      final ScheduleResponse response =
          Codec.read("{\"registrationId\":\"rid\"}", ScheduleResponse.class);

      assertThat(response.success()).isFalse();
      assertThat(response.registration()).contains("rid");
      assertThat(response.oldStatus()).isNull();
      assertThat(response.errorCode()).isNull();
    }

    @Test
    void aSuccessFlagOfTheWrongShapeIsAnUnreadableResponse() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Codec.read("{\"success\":\"maybe\"}", TransactionResponse.class));
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Codec.read("{\"errors\":\"nope\"}", TransactionResponse.class));
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Codec.read("{\"errorCode\":1.5}", ScheduleResponse.class));
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Codec.read("{\"scheduleData\":[]}", TransactionResponse.class));
    }

    @Test
    void anErrorCodeThatIsNotANumberIsAnUnreadableResponse() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(
              () -> Codec.read("{\"errors\":[{\"errorCode\":\"x\"}]}", TransactionResponse.class))
          .withMessageContaining("errorCode");
    }

    @Test
    void readReportsMalformedJsonAndNonObjectsAsSyntaxErrors() {
      assertThatExceptionOfType(SyntaxException.class)
          .isThrownBy(() -> Codec.read("{\"success\":", TransactionResponse.class));
      assertThatExceptionOfType(SyntaxException.class)
          .isThrownBy(() -> Codec.read("[]", StatusResponse.class));
    }

    @Test
    void readRefusesATypeItDoesNotRead() {
      assertThatIllegalArgumentException()
          .isThrownBy(() -> Codec.read("{}", String.class))
          .withMessage("not a response this codec reads: java.lang.String");
      assertThatIllegalArgumentException()
          .isThrownBy(() -> Codec.read("{}", PaymentRequest.class))
          .withMessageContaining("PaymentRequest");
    }

    @Test
    void readsEachSupportedTypeFromText() {
      assertThat(Codec.read("{\"success\":true}", TransactionResponse.class)).isNotNull();
      assertThat(Codec.read("{\"success\":true}", StatusResponse.class)).isNotNull();
      assertThat(Codec.read("{\"success\":true}", ScheduleResponse.class)).isNotNull();
      assertThat(Codec.read("{\"success\":true}", OptionsResponse.class).success()).isTrue();
      assertThat(Codec.read("{\"result\":\"OK\"}", Notification.class).isSuccess()).isTrue();
    }

    @Test
    void readsFromAnAlreadyParsedMap() {
      final Map<String, Object> json = Json.parseObject("{\"success\":true,\"uuid\":\"u\"}");

      assertThat(Codec.transactionResponse(json).uuid()).isEqualTo("u");
      assertThat(Codec.statusResponse(json).uuid()).isEqualTo("u");
      assertThat(Codec.scheduleResponse(json).success()).isTrue();
      assertThat(Codec.optionsResponse(json).success()).isTrue();
      assertThat(Codec.notification(json).uuid()).isEqualTo("u");
    }
  }

  @Nested
  class ReadingOptions {

    private static OptionsResponse options(final String json) {
      return Codec.read(json, OptionsResponse.class);
    }

    @Test
    void anArrayOfKeyValueObjects() {
      assertThat(
              options(
                      "{\"success\":true,\"options\":[{\"key\":\"a\",\"value\":\"A\"},"
                          + "{\"key\":\"b\",\"value\":1.50},{\"key\":\"c\",\"value\":true},{\"key\":\"d\"}]}")
                  .options())
          .containsExactly(
              new Option("a", "A"),
              new Option("b", "1.50"),
              new Option("c", "true"),
              new Option("d", null));
    }

    @Test
    @DisplayName(
        "a map of key to value is read in document order, as the endpoint's own example sends it")
    void aMapOfKeysToValues() {
      assertThat(
              options("{\"options\":{\"z\":\"Zed\",\"a\":2,\"t\":false,\"nil\":null}}").options())
          .containsExactly(
              new Option("z", "Zed"),
              new Option("a", "2"),
              new Option("t", "false"),
              new Option("nil", null));
    }

    @Test
    @DisplayName(
        "an entry that is not an object becomes an empty option rather than a failed lookup")
    void anOddEntry() {
      assertThat(
              options("{\"options\":[\"x\",5,null,[1],{\"key\":\"k\",\"value\":\"v\"}]}").options())
          .containsExactly(
              new Option(null, null),
              new Option(null, null),
              new Option(null, null),
              new Option(null, null),
              new Option("k", "v"));
    }

    @Test
    @DisplayName("a nested value reads as an empty string, in both layouts")
    void aNestedValue() {
      assertThat(
              options(
                      "{\"options\":[{\"key\":\"a\",\"value\":{\"x\":1}},"
                          + "{\"key\":{\"y\":2},\"value\":[1]}]}")
                  .options())
          .containsExactly(new Option("a", ""), new Option("", ""));
      assertThat(options("{\"options\":{\"a\":{\"x\":1},\"b\":[1]}}").options())
          .containsExactly(new Option("a", ""), new Option("b", ""));
    }

    @Test
    void anythingElseIsNoOptions() {
      assertThat(options("{\"options\":\"nope\"}").options()).isEmpty();
      assertThat(options("{\"options\":5}").options()).isEmpty();
      assertThat(options("{\"options\":null}").options()).isEmpty();
      assertThat(options("{}").options()).isEmpty();
      assertThat(options("{\"options\":[]}").options()).isEmpty();
      assertThat(options("{\"options\":{}}").options()).isEmpty();
    }

    @Test
    void errorFields() {
      final OptionsResponse response =
          options("{\"success\":false,\"error\":\"E\",\"errorMessage\":\"EM\"}");

      assertThat(response.success()).isFalse();
      assertThat(response.error()).isEqualTo("E");
      assertThat(response.errorMessage()).isEqualTo("EM");
      assertThat(response.failure()).contains("EM");
    }
  }

  @Nested
  class ReadingReturnData {

    private static ReturnData returnData(final String returnDataJson) {
      return Codec.read("{\"returnData\":" + returnDataJson + "}", TransactionResponse.class)
          .returnData();
    }

    @Test
    void flatCardData() {
      final ReturnData data =
          returnData(
              """
                    {"_TYPE":"cardData","type":"visa","cardHolder":"A B","expiryMonth":"12","expiryYear":"2030",
                     "binDigits":"411111","firstSixDigits":"411111","lastFourDigits":"1111","fingerprint":"fp",
                     "threeDSecure":"OK","binBrand":"VISA","binBank":"Bank","binType":"CREDIT","binLevel":"GOLD",
                     "binCountry":"SI"}""");

      assertThat(data)
          .isEqualTo(
              new CardData(
                  "cardData",
                  "visa",
                  "A B",
                  "12",
                  "2030",
                  "411111",
                  "411111",
                  "1111",
                  "fp",
                  "OK",
                  "VISA",
                  "Bank",
                  "CREDIT",
                  "GOLD",
                  "SI"));
    }

    @Test
    void phoneData() {
      assertThat(
              returnData(
                  "{\"_TYPE\":\"phoneData\",\"phoneNumber\":\"+386\",\"country\":\"SI\","
                      + "\"operator\":\"op\"}"))
          .isEqualTo(new ReturnPhoneData("phoneData", "+386", "SI", "op"));
    }

    @Test
    void ibanData() {
      assertThat(
              returnData(
                  """
                    {"_TYPE":"ibanData","accountOwner":"Ada","iban":"DE89","bic":"COBA","mandateId":"M",
                     "mandateDate":"D","bankName":"BN","bankBranchName":"BB","country":"DE"}"""))
          .isEqualTo(
              new ReturnIbanData("ibanData", "Ada", "DE89", "COBA", "M", "D", "BN", "BB", "DE"));
    }

    @Test
    void walletData() {
      assertThat(
              returnData(
                  "{\"_TYPE\":\"walletData\",\"walletReferenceId\":\"w\",\"walletOwner\":\"o\","
                      + "\"walletType\":\"t\"}"))
          .isEqualTo(new ReturnWalletData("walletData", "w", "o", "t"));
    }

    @Test
    void anUnknownDiscriminatorIsNullRatherThanAGuess() {
      assertThat(returnData("{\"_TYPE\":\"paypalData\",\"lastFourDigits\":\"1111\"}")).isNull();
    }

    @Test
    void aNestedCardWithoutItsOwnTypeIsGivenTheKeyItArrivedUnder() {
      assertThat(returnData("{\"cardData\":{\"type\":\"visa\",\"lastFourDigits\":\"1111\"}}"))
          .isInstanceOfSatisfying(
              CardData.class,
              card -> {
                assertThat(card.type()).isEqualTo("cardData");
                assertThat(card.brand()).isEqualTo("visa");
              });
      assertThat(returnData("{\"creditcardData\":{\"type\":\"visa\"}}"))
          .isInstanceOfSatisfying(
              CardData.class, card -> assertThat(card.type()).isEqualTo("creditcardData"));
    }

    @Test
    void aNestedCardWithItsOwnTypeKeepsIt() {
      assertThat(
              returnData("{\"creditcardData\":{\"_TYPE\":\"cardData\",\"type\":\"mastercard\"}}"))
          .isInstanceOfSatisfying(
              CardData.class,
              card -> {
                assertThat(card.type()).isEqualTo("cardData");
                assertThat(card.brand()).isEqualTo("mastercard");
              });
    }

    @Test
    void aNestedCardWinsOverAFlatDiscriminator() {
      assertThat(returnData("{\"_TYPE\":\"phoneData\",\"cardData\":{\"type\":\"visa\"}}"))
          .isInstanceOf(CardData.class);
    }

    @Test
    void aWrapperThatIsNotAnObjectIsSkippedInFavourOfTheNextKey() {
      assertThat(returnData("{\"cardData\":null,\"creditcardData\":{\"lastFourDigits\":\"4242\"}}"))
          .isInstanceOfSatisfying(
              CardData.class,
              card -> {
                assertThat(card.type()).isEqualTo("creditcardData");
                assertThat(card.lastFourDigits()).isEqualTo("4242");
              });
      assertThat(returnData("{\"cardData\":\"x\",\"lastFourDigits\":\"4242\"}"))
          .isInstanceOfSatisfying(
              CardData.class,
              card -> {
                assertThat(card.type()).isNull();
                assertThat(card.lastFourDigits()).isEqualTo("4242");
              });
    }

    @Test
    void cardShapedFieldsWithNoTypeAreReadAsACard() {
      assertThat(returnData("{\"lastFourDigits\":\"1111\",\"type\":\"visa\"}"))
          .isInstanceOfSatisfying(
              CardData.class,
              card -> {
                assertThat(card.type()).isNull();
                assertThat(card.brand()).isEqualTo("visa");
              });
      assertThat(returnData("{\"cardHolder\":\"A B\"}"))
          .isInstanceOfSatisfying(
              CardData.class, card -> assertThat(card.cardHolder()).isEqualTo("A B"));
    }

    @Test
    @DisplayName(
        "a discriminator that is not text does not select a variant; card-shaped fields still read")
    void aNonTextDiscriminator() {
      assertThat(returnData("{\"_TYPE\":5}")).isNull();
      assertThat(returnData("{\"_TYPE\":5,\"lastFourDigits\":\"1111\"}"))
          .isInstanceOfSatisfying(CardData.class, card -> assertThat(card.type()).isEqualTo("5"));
    }

    @Test
    void nothingRecognisableIsNull() {
      assertThat(returnData("{}")).isNull();
      assertThat(returnData("{\"foo\":1,\"bar\":[2]}")).isNull();
    }

    static Stream<Arguments> notObjects() {
      return Stream.of(
          Arguments.of("\"text\""),
          Arguments.of("[]"),
          Arguments.of("[{\"_TYPE\":\"cardData\"}]"),
          Arguments.of("5"),
          Arguments.of("true"),
          Arguments.of("null"));
    }

    @ParameterizedTest(name = "[{index}] returnData {0}")
    @MethodSource("notObjects")
    @DisplayName(
        "a returnData that is not an object is read as absent, not as an unreadable response")
    void aNonObjectReturnDataIsAbsent(final String value) {
      assertThat(returnData(value)).isNull();
    }

    @Test
    void anAbsentReturnDataIsNull() {
      assertThat(Codec.read("{}", TransactionResponse.class).returnData()).isNull();
    }

    @Test
    void aCardFieldOfTheWrongShapeIsStillAnUnreadableResponse() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> returnData("{\"_TYPE\":\"cardData\",\"lastFourDigits\":{}}"));
    }

    @Test
    void cardTypeSeenThroughTheStatusAndNotificationReaders() {
      final String body = "\"returnData\":{\"_TYPE\":\"cardData\",\"lastFourDigits\":\"1111\"}";

      assertThat(Codec.read("{" + body + "}", StatusResponse.class).cardData()).isPresent();
      assertThat(Codec.read("{" + body + "}", Notification.class).cardData()).isPresent();
    }
  }

  @Nested
  class ReadingNotifications {

    private static Notification read(final String json) {
      return Codec.read(json, Notification.class);
    }

    @Test
    void readsEveryField() {
      final Notification n =
          read(
              """
                    {"result":"ERROR","uuid":"u","merchantTransactionId":"m","purchaseId":"p",
                     "transactionType":"CHARGEBACK-REVERSAL","paymentMethod":"Visa","amount":"10.00","currency":"EUR",
                     "message":"msg","code":2016,"adapterMessage":"am","adapterCode":"ac",
                     "notificationSource":"ADAPTER","originalAmount":12.5,"originalCurrency":"USD",
                     "merchantMetaData":"mm","customer":{"email":"a@b.c"},
                     "returnData":{"_TYPE":"walletData","walletType":"t"},
                     "scheduleData":{"scheduleId":"s"},
                     "chargebackData":{"originalUuid":"o","originalMerchantTransactionId":"om","amount":"5.00",
                                       "currency":"EUR","reason":"r","chargebackDateTime":"cdt"},
                     "chargebackReversalData":{"originalUuid":"o2","originalMerchantTransactionId":"om2",
                                               "chargebackUuid":"cu","amount":5,"currency":"EUR","reason":"r2",
                                               "reversalDateTime":"rdt"},
                     "extraData":{"k":"v","n":1}}""");

      assertThat(n.result()).isEqualTo(NotificationResult.ERROR);
      assertThat(n.uuid()).isEqualTo("u");
      assertThat(n.merchantTransactionId()).isEqualTo("m");
      assertThat(n.purchaseId()).isEqualTo("p");
      assertThat(n.transactionType()).isEqualTo(TransactionType.CHARGEBACK_REVERSAL);
      assertThat(n.paymentMethod()).isEqualTo("Visa");
      assertThat(n.amount()).isEqualTo(new BigDecimal("10.00"));
      assertThat(n.currency()).isEqualTo("EUR");
      assertThat(n.message()).isEqualTo("msg");
      assertThat(n.code()).isEqualTo(2016);
      assertThat(n.adapterMessage()).isEqualTo("am");
      assertThat(n.adapterCode()).isEqualTo("ac");
      assertThat(n.notificationSource()).isEqualTo("ADAPTER");
      assertThat(n.originalAmount()).isEqualTo(new BigDecimal("12.5"));
      assertThat(n.originalCurrency()).isEqualTo("USD");
      assertThat(n.merchantMetaData()).isEqualTo("mm");
      assertThat(n.customer().email()).isEqualTo("a@b.c");
      assertThat(n.returnData()).isEqualTo(new ReturnWalletData("walletData", null, null, "t"));
      assertThat(n.scheduleData().scheduleId()).isEqualTo("s");
      assertThat(n.chargebackData().originalUuid()).isEqualTo("o");
      assertThat(n.chargebackData().originalMerchantTransactionId()).isEqualTo("om");
      assertThat(n.chargebackData().amount()).isEqualTo(new BigDecimal("5.00"));
      assertThat(n.chargebackData().currency()).isEqualTo("EUR");
      assertThat(n.chargebackData().reason()).isEqualTo("r");
      assertThat(n.chargebackData().chargebackDateTime()).isEqualTo("cdt");
      assertThat(n.chargebackReversalData().chargebackUuid()).isEqualTo("cu");
      assertThat(n.chargebackReversalData().amount()).isEqualTo(new BigDecimal("5"));
      assertThat(n.chargebackReversalData().reversalDateTime()).isEqualTo("rdt");
      assertThat(n.chargebackReversalData().originalMerchantTransactionId()).isEqualTo("om2");
      assertThat(n.chargebackReversalData().reason()).isEqualTo("r2");
      assertThat(n.chargebackReversalData().originalUuid()).isEqualTo("o2");
      assertThat(n.chargebackReversalData().currency()).isEqualTo("EUR");
      assertThat(n.extra("k")).contains("v");
      assertThat(n.extra("n")).contains("1");
      assertThat(n.isError()).isTrue();
      assertThat(n.isScheduled()).isTrue();
    }

    @Test
    @DisplayName("errorMessage and errorCode win over message and code when both arrive")
    void theSchemaNamesWin() {
      final Notification n =
          read("{\"errorMessage\":\"E\",\"message\":\"M\",\"errorCode\":1,\"code\":2}");

      assertThat(n.message()).isEqualTo("E");
      assertThat(n.code()).isEqualTo(1);
    }

    @Test
    void theProseNamesAreReadWhereTheSchemaNamesAreAbsent() {
      final Notification n = read("{\"message\":\"M\",\"code\":\"2016\"}");

      assertThat(n.message()).isEqualTo("M");
      assertThat(n.code()).isEqualTo(2016);
    }

    @Test
    @DisplayName("message and code are chosen independently of each other")
    void eachFieldFallsBackOnItsOwn() {
      final Notification schemaMessageProseCode = read("{\"errorMessage\":\"E\",\"code\":7}");
      final Notification proseMessageSchemaCode = read("{\"message\":\"M\",\"errorCode\":8}");

      assertThat(schemaMessageProseCode.message()).isEqualTo("E");
      assertThat(schemaMessageProseCode.code()).isEqualTo(7);
      assertThat(proseMessageSchemaCode.message()).isEqualTo("M");
      assertThat(proseMessageSchemaCode.code()).isEqualTo(8);
    }

    @Test
    void aSchemaErrorCodeOfZeroIsStillPresent() {
      assertThat(read("{\"errorCode\":0,\"code\":9}").code()).isZero();
    }

    @Test
    void neitherNameLeavesBothNull() {
      final Notification n = read("{\"result\":\"OK\"}");

      assertThat(n.message()).isNull();
      assertThat(n.code()).isNull();
      assertThat(n.isSuccess()).isTrue();
      assertThat(n.customer()).isNull();
      assertThat(n.returnData()).isNull();
      assertThat(n.scheduleData()).isNull();
      assertThat(n.chargebackData()).isNull();
      assertThat(n.chargebackReversalData()).isNull();
      assertThat(n.extraData()).isNull();
      assertThat(n.isScheduled()).isFalse();
    }

    @Test
    void anUnknownResultIsUnknown() {
      assertThat(read("{\"result\":\"SOMETHING\"}").result()).isEqualTo(NotificationResult.UNKNOWN);
      assertThat(read("{}").result()).isNull();
    }

    @Test
    void aCodeThatIsNotAnIntegerIsAnUnreadableCallback() {
      assertThatExceptionOfType(ShapeException.class).isThrownBy(() -> read("{\"code\":\"abc\"}"));
      assertThatExceptionOfType(ShapeException.class).isThrownBy(() -> read("{\"errorCode\":2.5}"));
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> read("{\"amount\":\"lots\"}"));
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> read("{\"customer\":\"x\"}"));
    }
  }
}
