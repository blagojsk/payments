package net.simonovski.payments.bankart.model;

import java.math.BigDecimal;
import java.util.Map;
import java.util.Objects;
import net.simonovski.payments.bankart.internal.Amounts;

/**
 * Completes a preauthorization. {@code referenceUuid} is the preauthorize's UUID.
 *
 * <p>An amount below the authorized one is a partial capture where the adapter supports it; the
 * remainder comes back in the response's {@code extraData.remainingAmount}.
 */
public record CaptureRequest(
    String merchantTransactionId,
    String referenceUuid,
    BigDecimal amount,
    String currency,
    String additionalId1,
    String additionalId2,
    Map<String, String> extraData,
    String merchantMetaData,
    String description) {

  public CaptureRequest {
    PaymentRequest.requireText(merchantTransactionId, "merchantTransactionId");
    PaymentRequest.requireText(referenceUuid, "referenceUuid");
    Objects.requireNonNull(amount, "amount");
    PaymentRequest.requireText(currency, "currency");
    Amounts.requireValid(amount, "amount");
  }

  public static CaptureRequest of(
      final String merchantTransactionId,
      final String referenceUuid,
      final BigDecimal amount,
      final String currency) {
    return new CaptureRequest(
        merchantTransactionId, referenceUuid, amount, currency, null, null, null, null, null);
  }
}
