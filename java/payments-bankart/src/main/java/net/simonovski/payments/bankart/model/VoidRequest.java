package net.simonovski.payments.bankart.model;

import java.math.BigDecimal;
import java.util.Map;
import net.simonovski.payments.bankart.internal.Amounts;

/**
 * Cancels a preauthorization. Amount and currency are optional and only meaningful for a partial
 * void, which not every adapter supports.
 */
public record VoidRequest(
    String merchantTransactionId,
    String referenceUuid,
    BigDecimal amount,
    String currency,
    String additionalId1,
    String additionalId2,
    Map<String, String> extraData,
    String merchantMetaData) {

  public VoidRequest {
    PaymentRequest.requireText(merchantTransactionId, "merchantTransactionId");
    PaymentRequest.requireText(referenceUuid, "referenceUuid");
    Amounts.requireValid(amount, "amount");
  }

  public static VoidRequest of(final String merchantTransactionId, final String referenceUuid) {
    return new VoidRequest(
        merchantTransactionId, referenceUuid, null, null, null, null, null, null);
  }
}
