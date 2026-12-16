package net.simonovski.payments.bankart.model;

import java.math.BigDecimal;
import net.simonovski.payments.bankart.internal.Amounts;

/**
 * Starts a schedule against an instrument that is already registered.
 *
 * <p>{@code registrationUuid} is the UUID of a register, debit-with-register or
 * preauthorize-with-register transaction, and is the only required field: amount, currency and
 * cadence are optional here because the gateway can take them from the registration, which is the
 * difference from the embedded {@link Schedule}.
 *
 * @param startDateTime a {@code DateTimeZone}, i.e. {@code 2026-04-14T01:00:00+00:00}
 */
public record StartScheduleRequest(
    String registrationUuid,
    BigDecimal amount,
    String currency,
    Integer periodLength,
    SchedulePeriodUnit periodUnit,
    String startDateTime,
    String merchantMetaData,
    String callbackUrl) {

  public StartScheduleRequest {
    PaymentRequest.requireText(registrationUuid, "registrationUuid");
    Amounts.requireValid(amount, "amount");
  }

  public static Builder builder(final String registrationUuid) {
    return new Builder(registrationUuid);
  }

  public static final class Builder {
    private final String registrationUuid;
    private BigDecimal amount;
    private String currency;
    private Integer periodLength;
    private SchedulePeriodUnit periodUnit;
    private String startDateTime;
    private String merchantMetaData;
    private String callbackUrl;

    private Builder(final String registrationUuid) {
      this.registrationUuid = registrationUuid;
    }

    public Builder amount(final BigDecimal v) {
      this.amount = v;
      return this;
    }

    public Builder currency(final String v) {
      this.currency = v;
      return this;
    }

    public Builder periodLength(final Integer v) {
      this.periodLength = v;
      return this;
    }

    public Builder periodUnit(final SchedulePeriodUnit v) {
      this.periodUnit = v;
      return this;
    }

    public Builder startDateTime(final String v) {
      this.startDateTime = v;
      return this;
    }

    public Builder merchantMetaData(final String v) {
      this.merchantMetaData = v;
      return this;
    }

    public Builder callbackUrl(final String v) {
      this.callbackUrl = v;
      return this;
    }

    /** Amount and cadence together, which is how the docs' own example sends them. */
    public Builder every(
        final int periodLength,
        final SchedulePeriodUnit periodUnit,
        final BigDecimal amount,
        final String currency) {
      this.periodLength = periodLength;
      this.periodUnit = periodUnit;
      this.amount = amount;
      this.currency = currency;
      return this;
    }

    public StartScheduleRequest build() {
      return new StartScheduleRequest(
          registrationUuid,
          amount,
          currency,
          periodLength,
          periodUnit,
          startDateTime,
          merchantMetaData,
          callbackUrl);
    }
  }
}
