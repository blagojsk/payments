package net.simonovski.payments.bankart.notification;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatExceptionOfType;
import static org.assertj.core.api.Assertions.assertThatNullPointerException;

import java.math.BigDecimal;
import net.simonovski.payments.bankart.Fixtures;
import net.simonovski.payments.bankart.exception.BankartNotificationException;
import net.simonovski.payments.bankart.model.TransactionType;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/** Every fixture here is synthetic, shaped like the API reference's notification examples. */
class NotificationParserTest {

  private final NotificationParser parser = new NotificationParser();

  @Test
  @DisplayName("the acknowledgement is the literal string OK")
  void acknowledgementContract() {
    assertThat(Notification.ACKNOWLEDGEMENT).isEqualTo("OK");
    assertThat(NotificationParser.acknowledgement()).isEqualTo("OK");
  }

  @Test
  void parsesTheSuccessNotification() {
    Notification notification = parser.parse(Fixtures.load("notification-success.json"));

    assertThat(notification.result()).isEqualTo(NotificationResult.OK);
    assertThat(notification.isSuccess()).isTrue();
    assertThat(notification.isError()).isFalse();
    assertThat(notification.isPending()).isFalse();
    assertThat(notification.uuid()).isEqualTo("7f3c91e2a4d05b8e6c15");
    assertThat(notification.merchantTransactionId()).isEqualTo("2026-03-14-0007");
    assertThat(notification.purchaseId()).isEqualTo("20260321-7f3c91e2a4d05b8e6c15");
    assertThat(notification.transactionType()).isEqualTo(TransactionType.DEBIT);
    assertThat(notification.paymentMethod()).isEqualTo("DirectDebit");
    assertThat(notification.amount()).isEqualByComparingTo("9.99");
    assertThat(notification.currency()).isEqualTo("EUR");
    assertThat(notification.customer().firstName()).isEqualTo("Ana");
    assertThat(notification.cardData().orElseThrow().lastFourDigits()).isEqualTo("1111");
    assertThat(notification.cardData().orElseThrow().binBrand()).isEqualTo("VISA");
    assertThat(notification.cardData().orElseThrow().type()).isEqualTo("cardData");
    assertThat(notification.cardData().orElseThrow().brand()).isEqualTo("visa");
  }

  @Test
  @DisplayName("emailVerified arrives as the string \"false\" in the docs' own example")
  void coercesStringBooleans() {
    Notification notification = parser.parse(Fixtures.load("notification-success.json"));

    assertThat(notification.customer().emailVerified()).isFalse();
  }

  @Test
  void parsesTheErrorNotification() {
    Notification notification = parser.parse(Fixtures.load("notification-error.json"));

    assertThat(notification.result()).isEqualTo(NotificationResult.ERROR);
    assertThat(notification.isError()).isTrue();
    assertThat(notification.message()).isEqualTo("STOLEN_CARD");
    // The field table types this as a number; the example sends a string. Both must read.
    assertThat(notification.code()).isEqualTo(2016);
    assertThat(notification.adapterMessage()).isEqualTo("Declined by the issuer");
    assertThat(notification.adapterCode()).isEqualTo("1234");
  }

  // The OpenAPI Callback schema names the error fields errorMessage/errorCode and publishes no
  // example, so the bodies below are built from the schema's property names and types rather than
  // copied from an example — the one exception to this class's rule, and the reason it is inline.

  @Test
  @DisplayName("the OpenAPI schema's errorMessage/errorCode read into message()/code()")
  void readsTheSchemaErrorFieldNames() {
    Notification notification =
        parser.parse(
            """
                {"result": "ERROR", "uuid": "7f3c91e2a4d05b8e6c15", "transactionType": "DEBIT",
                 "errorMessage": "STOLEN_CARD", "errorCode": 2016}""");

    assertThat(notification.message()).isEqualTo("STOLEN_CARD");
    assertThat(notification.code()).isEqualTo(2016);
  }

  @Test
  @DisplayName("where both spellings arrive, the OpenAPI name wins and neither shape fails")
  void schemaNameWinsWhenBothArrive() {
    Notification notification =
        parser.parse(
            """
                {"result": "ERROR", "uuid": "7f3c91e2a4d05b8e6c15", "transactionType": "DEBIT",
                 "message": "prose", "code": "1", "errorMessage": "schema", "errorCode": 2}""");

    assertThat(notification.message()).isEqualTo("schema");
    assertThat(notification.code()).isEqualTo(2);
  }

  @Test
  void absentErrorFieldsAreNull() {
    Notification notification = parser.parse(Fixtures.load("notification-success.json"));

    assertThat(notification.message()).isNull();
    assertThat(notification.code()).isNull();
  }

  @Test
  void parsesTheChargebackNotification() {
    Notification notification = parser.parse(Fixtures.load("notification-chargeback.json"));

    assertThat(notification.isChargeback()).isTrue();
    assertThat(notification.transactionType()).isEqualTo(TransactionType.CHARGEBACK);
    // The chargeback example sends amounts as JSON numbers where other examples send strings.
    assertThat(notification.amount()).isEqualByComparingTo(new BigDecimal("9.99"));
    ChargebackData chargeback = notification.chargebackData();
    assertThat(chargeback.originalUuid()).isEqualTo("OrigTx7Q2mK9");
    assertThat(chargeback.originalMerchantTransactionId()).isEqualTo("2026-03-14-0009");
    assertThat(chargeback.reason()).isEqualTo("Cardholder dispute");
    assertThat(chargeback.chargebackDateTime()).isEqualTo("2026-03-28T10:12:33Z");
    assertThat(chargeback.amount()).isEqualByComparingTo("9.99");
    assertThat(chargeback.currency()).isEqualTo("EUR");
  }

  @Test
  void parsesTheChargebackReversalNotification() {
    Notification notification =
        parser.parse(Fixtures.load("notification-chargeback-reversal.json"));

    assertThat(notification.transactionType()).isEqualTo(TransactionType.CHARGEBACK_REVERSAL);
    assertThat(notification.isChargeback()).isFalse();
    ChargebackReversalData reversal = notification.chargebackReversalData();
    assertThat(reversal.chargebackUuid()).isEqualTo("Cbk5Wn8Rt3Lp0Z");
    assertThat(reversal.originalUuid()).isEqualTo("OrigTx7Q2mK9");
    assertThat(reversal.originalMerchantTransactionId()).isEqualTo("2026-03-14-0011");
    assertThat(reversal.reason()).isEqualTo("Dispute resolved");
    assertThat(reversal.reversalDateTime()).isEqualTo("2026-04-03T11:47:05Z");
    assertThat(reversal.amount()).isEqualByComparingTo("9.99");
    assertThat(reversal.currency()).isEqualTo("EUR");
  }

  @Test
  void parsesTheAccountUpdaterNotification() {
    Notification notification = parser.parse(Fixtures.load("notification-account-updater.json"));

    assertThat(notification.transactionType()).isEqualTo(TransactionType.REGISTER);
    assertThat(notification.extra("lastCardUpdateResult")).contains("updated");
    assertThat(notification.extra("lastCardUpdateDate")).contains("2026-02-11");
    assertThat(notification.extra("absent")).isEmpty();
    assertThat(notification.cardData().orElseThrow().binBrand()).isEqualTo("MASTERCARD");
    assertThat(notification.cardData().orElseThrow().expiryYear()).isEqualTo("2050");
  }

  @Test
  void parsesTheNetworkTokenNotification() {
    Notification notification = parser.parse(Fixtures.load("notification-network-token.json"));

    assertThat(notification.extra("networkTokenStatus")).contains("suspended");
    assertThat(notification.cardData().orElseThrow().binLevel()).isEqualTo("CLASSIC");
  }

  @Test
  @DisplayName("a result value we have never seen reads as UNKNOWN rather than failing")
  void unknownEnumValuesDoNotBreakParsing() {
    Notification notification =
        parser.parse("{\"result\":\"SOMETHING_NEW\",\"transactionType\":\"NEWTYPE\"}");

    assertThat(notification.result()).isEqualTo(NotificationResult.UNKNOWN);
    assertThat(notification.transactionType()).isEqualTo(TransactionType.UNKNOWN);
  }

  @Test
  @DisplayName("a field the gateway adds later is ignored, not fatal")
  void unknownFieldsAreIgnored() {
    Notification notification =
        parser.parse("{\"result\":\"OK\",\"somethingAddedIn2027\":\"value\"}");

    assertThat(notification.isSuccess()).isTrue();
  }

  @Test
  void reportsPendingSeparately() {
    Notification notification = parser.parse("{\"result\":\"PENDING\"}");

    assertThat(notification.isPending()).isTrue();
    assertThat(notification.isSuccess()).isFalse();
  }

  @Test
  void exposesReconciliationRestatements() {
    Notification notification =
        parser.parse(
            "{\"result\":\"OK\",\"notificationSource\":\"reconciliation\",\"amount\":\"8.50\","
                + "\"originalAmount\":\"9.99\",\"originalCurrency\":\"EUR\"}");

    assertThat(notification.restatedBy()).contains("reconciliation");
    assertThat(notification.originalAmount()).isEqualByComparingTo("9.99");
    assertThat(notification.originalCurrency()).isEqualTo("EUR");
    assertThat(notification.amount()).isEqualByComparingTo("8.50");
  }

  @Test
  void hasNoRestatementWhenTheGatewayReportsNone() {
    assertThat(parser.parse("{\"result\":\"OK\"}").restatedBy()).isEmpty();
    assertThat(parser.parse("{\"result\":\"OK\"}").extra("anything")).isEmpty();
  }

  @Test
  void rejectsAMalformedBody() {
    assertThatExceptionOfType(BankartNotificationException.class)
        .isThrownBy(() -> parser.parse("this is not json"))
        .withMessageContaining("Could not parse");
  }

  @Test
  void rejectsAnEmptyBody() {
    assertThatExceptionOfType(BankartNotificationException.class)
        .isThrownBy(() -> parser.parse(""))
        .withMessageContaining("empty");
  }

  @Test
  void rejectsANullBody() {
    assertThatNullPointerException().isThrownBy(() -> parser.parse((String) null));
    assertThatNullPointerException().isThrownBy(() -> parser.parse((byte[]) null));
  }

  @Test
  @DisplayName("a body that is valid JSON but not an object is refused, not half-read")
  void rejectsANonObjectBody() {
    assertThatExceptionOfType(BankartNotificationException.class)
        .isThrownBy(() -> parser.parse("[]"));
    assertThatExceptionOfType(BankartNotificationException.class)
        .isThrownBy(() -> parser.parse("\"OK\""));
  }

  @Test
  @DisplayName("a field of the wrong shape is refused rather than read as null")
  void rejectsAFieldOfTheWrongShape() {
    assertThatExceptionOfType(BankartNotificationException.class)
        .isThrownBy(() -> parser.parse("{\"result\":\"OK\",\"customer\":\"not-an-object\"}"));
  }
}
