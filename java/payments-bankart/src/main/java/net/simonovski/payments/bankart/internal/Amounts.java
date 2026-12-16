package net.simonovski.payments.bankart.internal;

import java.math.BigDecimal;

/**
 * NOT API. The precision rule for monetary amounts: "decimals separated by ., max. 3 decimals".
 *
 * <p>Amounts travel as JSON strings rather than numbers; {@link Json#amount} writes them with
 * {@code toPlainString}, so a value carrying an exponent (which {@code new BigDecimal("9.99E+2")}
 * legitimately does) is never transmitted in scientific notation.
 */
public final class Amounts {

  public static final int MAX_SCALE = 3;

  private Amounts() {}

  /**
   * Rejects an over-precise amount at construction, where the stack trace still names the caller,
   * instead of letting the gateway reject it as a 1002 minutes later.
   */
  public static BigDecimal requireValid(final BigDecimal amount, final String field) {
    if (amount == null) {
      return null;
    }
    if (amount.scale() > MAX_SCALE) {
      throw new IllegalArgumentException(
          field + " must have at most " + MAX_SCALE + " decimals, got " + amount.toPlainString());
    }
    return amount;
  }
}
