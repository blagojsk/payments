package net.simonovski.payments.bankart.model;

import java.util.Map;

/**
 * Stores a customer's payment instrument without charging it. The resulting {@code uuid} is what
 * later debits pass as {@code referenceUuid}.
 *
 * <p>The alternative is a debit carrying {@code withRegister}, which charges and stores in one
 * step.
 */
public record RegisterRequest(
    String merchantTransactionId,
    String additionalId1,
    String additionalId2,
    Map<String, String> extraData,
    String merchantMetaData,
    String successUrl,
    String cancelUrl,
    String errorUrl,
    String callbackUrl,
    String transactionToken,
    String description,
    Customer customer,
    ThreeDSecureData threeDSecureData,
    Schedule schedule,
    PayByLink payByLink,
    String language) {

  public RegisterRequest {
    PaymentRequest.requireText(merchantTransactionId, "merchantTransactionId");
  }

  public static Builder builder(final String merchantTransactionId) {
    return new Builder(merchantTransactionId);
  }

  public static final class Builder {
    private final String merchantTransactionId;
    private String additionalId1;
    private String additionalId2;
    private Map<String, String> extraData;
    private String merchantMetaData;
    private String successUrl;
    private String cancelUrl;
    private String errorUrl;
    private String callbackUrl;
    private String transactionToken;
    private String description;
    private Customer customer;
    private ThreeDSecureData threeDSecureData;
    private Schedule schedule;
    private PayByLink payByLink;
    private String language;

    private Builder(final String merchantTransactionId) {
      this.merchantTransactionId = merchantTransactionId;
    }

    public Builder additionalId1(final String v) {
      this.additionalId1 = v;
      return this;
    }

    public Builder additionalId2(final String v) {
      this.additionalId2 = v;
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

    public Builder transactionToken(final String v) {
      this.transactionToken = v;
      return this;
    }

    public Builder description(final String v) {
      this.description = v;
      return this;
    }

    public Builder customer(final Customer v) {
      this.customer = v;
      return this;
    }

    public Builder threeDSecureData(final ThreeDSecureData v) {
      this.threeDSecureData = v;
      return this;
    }

    public Builder schedule(final Schedule v) {
      this.schedule = v;
      return this;
    }

    public Builder payByLink(final PayByLink v) {
      this.payByLink = v;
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

    public RegisterRequest build() {
      return new RegisterRequest(
          merchantTransactionId,
          additionalId1,
          additionalId2,
          extraData,
          merchantMetaData,
          successUrl,
          cancelUrl,
          errorUrl,
          callbackUrl,
          transactionToken,
          description,
          customer,
          threeDSecureData,
          schedule,
          payByLink,
          language);
    }
  }
}
