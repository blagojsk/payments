package net.simonovski.payments.bankart.model;

import java.math.BigDecimal;
import java.util.Map;
import java.util.Objects;
import net.simonovski.payments.bankart.internal.Amounts;
import net.simonovski.payments.internal.Text;

/**
 * Credits the customer's account.
 *
 * <p>The destination comes from either a {@code referenceUuid} (a stored instrument) or a {@code
 * transactionToken}; the docs require at least one, which the constructor enforces rather than
 * leaving to a round trip.
 */
public record PayoutRequest(
    String merchantTransactionId,
    BigDecimal amount,
    String currency,
    String referenceUuid,
    String transactionToken,
    String additionalId1,
    String additionalId2,
    Map<String, String> extraData,
    String merchantMetaData,
    String callbackUrl,
    String description,
    Customer customer,
    PayByLink payByLink) {

  public PayoutRequest {
    PaymentRequest.requireText(merchantTransactionId, "merchantTransactionId");
    Objects.requireNonNull(amount, "amount");
    PaymentRequest.requireText(currency, "currency");
    Amounts.requireValid(amount, "amount");
    boolean hasReference = !Text.isBlank(referenceUuid);
    boolean hasToken = !Text.isBlank(transactionToken);
    if (!hasReference && !hasToken) {
      throw new IllegalArgumentException("a payout needs either referenceUuid or transactionToken");
    }
  }

  public static PayoutRequest toReference(
      final String merchantTransactionId,
      final String referenceUuid,
      final BigDecimal amount,
      final String currency) {
    return new PayoutRequest(
        merchantTransactionId,
        amount,
        currency,
        referenceUuid,
        null,
        null,
        null,
        null,
        null,
        null,
        null,
        null,
        null);
  }
}
