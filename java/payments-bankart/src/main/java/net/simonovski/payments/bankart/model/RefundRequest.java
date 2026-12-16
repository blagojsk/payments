package net.simonovski.payments.bankart.model;

import java.math.BigDecimal;
import java.util.Map;
import java.util.Objects;
import net.simonovski.payments.bankart.internal.Amounts;

/**
 * Reverses a debit or a capture, in full or in part. {@code referenceUuid} is that transaction's
 * UUID.
 */
public record RefundRequest(
    String merchantTransactionId,
    String referenceUuid,
    BigDecimal amount,
    String currency,
    String additionalId1,
    String additionalId2,
    Map<String, String> extraData,
    String merchantMetaData,
    String callbackUrl,
    String transactionToken,
    String description) {

  public RefundRequest {
    PaymentRequest.requireText(merchantTransactionId, "merchantTransactionId");
    PaymentRequest.requireText(referenceUuid, "referenceUuid");
    Objects.requireNonNull(amount, "amount");
    PaymentRequest.requireText(currency, "currency");
    Amounts.requireValid(amount, "amount");
  }

  public static RefundRequest of(
      final String merchantTransactionId,
      final String referenceUuid,
      final BigDecimal amount,
      final String currency) {
    return new RefundRequest(
        merchantTransactionId,
        referenceUuid,
        amount,
        currency,
        null,
        null,
        null,
        null,
        null,
        null,
        null);
  }
}
