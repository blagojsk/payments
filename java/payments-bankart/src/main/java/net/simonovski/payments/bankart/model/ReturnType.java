package net.simonovski.payments.bankart.model;

/**
 * What the caller must do next with a transaction response.
 *
 * <p>{@link #UNKNOWN} exists because the docs reserve the right to add enum values and require
 * integrators to cope: a value we have never heard of must not become a parse failure in the middle
 * of a payment.
 */
public enum ReturnType {
  FINISHED,
  REDIRECT,
  HTML,
  PENDING,
  ERROR,
  UNKNOWN;

  public static ReturnType fromWire(final String value) {
    if (value == null) {
      return UNKNOWN;
    }
    for (ReturnType type : values()) {
      if (type != UNKNOWN && type.name().equalsIgnoreCase(value)) {
        return type;
      }
    }
    return UNKNOWN;
  }

  public String wireValue() {
    return name();
  }
}
