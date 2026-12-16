package net.simonovski.payments.bankart.model;

import java.math.BigDecimal;
import java.util.Map;
import java.util.Objects;
import net.simonovski.payments.bankart.internal.Amounts;

/**
 * Raises or prolongs an authorization already taken by a preauthorize.
 *
 * <p>{@code referenceUuid} is that preauthorize's UUID. The amount is the INCREMENT, not the new
 * total — the scheme treats this as an additional authorization on the same instrument, which is
 * why it carries a {@code merchantTransactionId} of its own.
 */
public record IncrementalAuthorizationRequest(
    String merchantTransactionId,
    String referenceUuid,
    BigDecimal amount,
    String currency,
    String additionalId1,
    String additionalId2,
    String referenceSchemeLifecycleIdentifier,
    Map<String, String> extraData,
    String merchantMetaData,
    String successUrl,
    String cancelUrl,
    String errorUrl,
    String callbackUrl,
    String description,
    TransactionIndicator transactionIndicator,
    String language) {

  public IncrementalAuthorizationRequest {
    PaymentRequest.requireText(merchantTransactionId, "merchantTransactionId");
    PaymentRequest.requireText(referenceUuid, "referenceUuid");
    Objects.requireNonNull(amount, "amount");
    PaymentRequest.requireText(currency, "currency");
    Amounts.requireValid(amount, "amount");
  }

  public static IncrementalAuthorizationRequest of(
      final String merchantTransactionId,
      final String referenceUuid,
      final BigDecimal amount,
      final String currency) {
    return new IncrementalAuthorizationRequest(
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
        null,
        null,
        null,
        null,
        null,
        null);
  }

  public static Builder builder(
      final String merchantTransactionId,
      final String referenceUuid,
      final BigDecimal amount,
      final String currency) {
    return new Builder(merchantTransactionId, referenceUuid, amount, currency);
  }

  public static final class Builder {
    private final String merchantTransactionId;
    private final String referenceUuid;
    private final BigDecimal amount;
    private final String currency;
    private String additionalId1;
    private String additionalId2;
    private String referenceSchemeLifecycleIdentifier;
    private Map<String, String> extraData;
    private String merchantMetaData;
    private String successUrl;
    private String cancelUrl;
    private String errorUrl;
    private String callbackUrl;
    private String description;
    private TransactionIndicator transactionIndicator;
    private String language;

    private Builder(
        final String merchantTransactionId,
        final String referenceUuid,
        final BigDecimal amount,
        final String currency) {
      this.merchantTransactionId = merchantTransactionId;
      this.referenceUuid = referenceUuid;
      this.amount = amount;
      this.currency = currency;
    }

    public Builder additionalId1(final String v) {
      this.additionalId1 = v;
      return this;
    }

    public Builder additionalId2(final String v) {
      this.additionalId2 = v;
      return this;
    }

    public Builder referenceSchemeLifecycleIdentifier(final String v) {
      this.referenceSchemeLifecycleIdentifier = v;
      return this;
    }

    public Builder extraData(final Map<String, String> v) {
      this.extraData = v;
      return this;
    }

    public Builder merchantMetaData(final String v) {
      this.merchantMetaData = v;
      return this;
    }

    public Builder successUrl(final String v) {
      this.successUrl = v;
      return this;
    }

    public Builder cancelUrl(final String v) {
      this.cancelUrl = v;
      return this;
    }

    public Builder errorUrl(final String v) {
      this.errorUrl = v;
      return this;
    }

    public Builder callbackUrl(final String v) {
      this.callbackUrl = v;
      return this;
    }

    public Builder description(final String v) {
      this.description = v;
      return this;
    }

    public Builder transactionIndicator(final TransactionIndicator v) {
      this.transactionIndicator = v;
      return this;
    }

    public Builder language(final String v) {
      this.language = v;
      return this;
    }

    public Builder redirectUrls(
        final String successUrl,
        final String cancelUrl,
        final String errorUrl,
        final String callbackUrl) {
      this.successUrl = successUrl;
      this.cancelUrl = cancelUrl;
      this.errorUrl = errorUrl;
      this.callbackUrl = callbackUrl;
      return this;
    }

    public IncrementalAuthorizationRequest build() {
      return new IncrementalAuthorizationRequest(
          merchantTransactionId,
          referenceUuid,
          amount,
          currency,
          additionalId1,
          additionalId2,
          referenceSchemeLifecycleIdentifier,
          extraData,
          merchantMetaData,
          successUrl,
          cancelUrl,
          errorUrl,
          callbackUrl,
          description,
          transactionIndicator,
          language);
    }
  }
}
