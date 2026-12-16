package net.simonovski.payments.bankart.model;

/** Whether 3-D Secure authentication is attempted for a transaction. */
public enum ThreeDSecureMode {
  OFF,
  OPTIONAL,
  MANDATORY,
  UNKNOWN;

  public static ThreeDSecureMode fromWire(final String value) {
    if (value == null) {
      return UNKNOWN;
    }
    for (ThreeDSecureMode mode : values()) {
      if (mode != UNKNOWN && mode.name().equalsIgnoreCase(value)) {
        return mode;
      }
    }
    return UNKNOWN;
  }

  public String wireValue() {
    return name();
  }
}
