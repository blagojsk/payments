package net.simonovski.payments.bankart.model;

import static org.assertj.core.api.Assertions.assertThat;

import net.simonovski.payments.bankart.internal.Codec;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/** All four {@code _TYPE} variants, so a non-card instrument stops reading as nothing. */
class ReturnDataTest {

  @Test
  void cardDataKeepsItsShape() throws Exception {
    ReturnData data =
        read(
            """
                {"_TYPE":"cardData","type":"visa","cardHolder":"Ana Petrova","expiryMonth":"12",
                 "expiryYear":"2022","binDigits":"41111111","firstSixDigits":"411111",
                 "lastFourDigits":"1111","fingerprint":"9s92","threeDSecure":"OFF","binBrand":"VISA",
                 "binBank":"CHASE","binType":"credit","binLevel":"CLASSIC","binCountry":"US"}""");

    assertThat(data).isInstanceOf(CardData.class);
    CardData card = (CardData) data;
    assertThat(card.type()).isEqualTo("cardData");
    assertThat(card.brand()).isEqualTo("visa");
    assertThat(card.lastFourDigits()).isEqualTo("1111");
    assertThat(card.binCountry()).isEqualTo("US");
    assertThat(card.binType()).isEqualTo("credit");
    assertThat(card.binLevel()).isEqualTo("CLASSIC");
    assertThat(card.binBank()).isEqualTo("CHASE");
    assertThat(card.cardHolder()).isEqualTo("Ana Petrova");
    assertThat(card.expiryMonth()).isEqualTo("12");
    assertThat(card.expiryYear()).isEqualTo("2022");
    assertThat(card.binDigits()).isEqualTo("41111111");
    assertThat(card.firstSixDigits()).isEqualTo("411111");
    assertThat(card.fingerprint()).isEqualTo("9s92");
    assertThat(card.threeDSecure()).isEqualTo("OFF");
    assertThat(card.binBrand()).isEqualTo("VISA");
  }

  @Test
  void ibanDataParsesRatherThanReadingAsNull() throws Exception {
    ReturnData data =
        read(
            """
                {"_TYPE":"ibanData","accountOwner":"Ana Petrova","iban":"AT483200000012345864",
                 "bic":"EXMPATW1","mandateId":"1234","mandateDate":"2026-03-01",
                 "bankName":"Example Bank","bankBranchName":"Graz","country":"AT"}""");

    assertThat(data).isInstanceOf(ReturnIbanData.class);
    ReturnIbanData iban = (ReturnIbanData) data;
    assertThat(iban.type()).isEqualTo("ibanData");
    assertThat(iban.accountOwner()).isEqualTo("Ana Petrova");
    assertThat(iban.iban()).isEqualTo("AT483200000012345864");
    assertThat(iban.bic()).isEqualTo("EXMPATW1");
    assertThat(iban.mandateId()).isEqualTo("1234");
    assertThat(iban.mandateDate()).isEqualTo("2026-03-01");
    assertThat(iban.bankName()).isEqualTo("Example Bank");
    assertThat(iban.bankBranchName()).isEqualTo("Graz");
    assertThat(iban.country()).isEqualTo("AT");
  }

  @Test
  void phoneData() throws Exception {
    ReturnData data =
        read(
            "{\"_TYPE\":\"phoneData\",\"phoneNumber\":\"+38970123456\","
                + "\"country\":\"MK\",\"operator\":\"A1\"}");

    assertThat(data).isInstanceOf(ReturnPhoneData.class);
    ReturnPhoneData phone = (ReturnPhoneData) data;
    assertThat(phone.type()).isEqualTo("phoneData");
    assertThat(phone.phoneNumber()).isEqualTo("+38970123456");
    assertThat(phone.country()).isEqualTo("MK");
    assertThat(phone.operator()).isEqualTo("A1");
  }

  @Test
  void walletData() throws Exception {
    ReturnData data =
        read(
            "{\"_TYPE\":\"walletData\",\"walletReferenceId\":\"WAL-0001\","
                + "\"walletOwner\":\"Ana Petrova\",\"walletType\":\"PayPal\"}");

    assertThat(data).isInstanceOf(ReturnWalletData.class);
    ReturnWalletData wallet = (ReturnWalletData) data;
    assertThat(wallet.type()).isEqualTo("walletData");
    assertThat(wallet.walletReferenceId()).isEqualTo("WAL-0001");
    assertThat(wallet.walletOwner()).isEqualTo("Ana Petrova");
    assertThat(wallet.walletType()).isEqualTo("PayPal");
  }

  @Test
  @DisplayName("the status API's nested card shape still reads as a card")
  void nestedCardShapes() throws Exception {
    assertThat(read("{\"creditcardData\":{\"lastFourDigits\":\"4321\"}}"))
        .isInstanceOfSatisfying(
            CardData.class,
            card -> {
              assertThat(card.lastFourDigits()).isEqualTo("4321");
              assertThat(card.type()).isEqualTo("creditcardData");
            });
    assertThat(read("{\"cardData\":{\"lastFourDigits\":\"9999\",\"_TYPE\":\"cardData\"}}"))
        .isInstanceOfSatisfying(
            CardData.class, card -> assertThat(card.type()).isEqualTo("cardData"));
  }

  @Test
  @DisplayName("a flat card payload with no _TYPE is still a card")
  void flatCardWithoutDiscriminator() throws Exception {
    assertThat(read("{\"lastFourDigits\":\"1111\"}")).isInstanceOf(CardData.class);
    assertThat(read("{\"cardHolder\":\"Ana Petrova\"}")).isInstanceOf(CardData.class);
  }

  @Test
  void cardDataAccessorsAreReachableThroughEveryCarrier() throws Exception {
    String card = "{\"_TYPE\":\"cardData\",\"lastFourDigits\":\"1111\"}";
    String iban = "{\"_TYPE\":\"ibanData\",\"iban\":\"AT12\"}";

    assertThat(Codec.read(wrapTransaction(card), TransactionResponse.class).cardData())
        .hasValueSatisfying(c -> assertThat(c.lastFourDigits()).isEqualTo("1111"));
    assertThat(Codec.read(wrapTransaction(iban), TransactionResponse.class).cardData()).isEmpty();
    assertThat(Codec.read(wrapStatus(card), StatusResponse.class).cardData())
        .hasValueSatisfying(c -> assertThat(c.lastFourDigits()).isEqualTo("1111"));
    assertThat(Codec.read(wrapStatus(iban), StatusResponse.class).cardData()).isEmpty();
  }

  private static String wrapTransaction(final String returnData) {
    return "{\"success\":true,\"returnType\":\"FINISHED\",\"returnData\":" + returnData + "}";
  }

  private static String wrapStatus(final String returnData) {
    return "{\"success\":true,\"transactionStatus\":\"FINISHED\",\"returnData\":"
        + returnData
        + "}";
  }

  private ReturnData read(final String returnData) throws Exception {
    return Codec.read(wrapTransaction(returnData), TransactionResponse.class).returnData();
  }
}
