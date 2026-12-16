package net.simonovski.payments.bankart.model;

/** How a {@link ReturnType#REDIRECT} is meant to be presented. */
public enum RedirectType {
  IFRAME("iframe"),
  FULLPAGE("fullpage"),
  THREE_DS("3ds"),
  UNKNOWN("");

  private final String wire;

  RedirectType(final String wire) {
    this.wire = wire;
  }

  public static RedirectType fromWire(final String value) {
    if (value == null) {
      return UNKNOWN;
    }
    for (RedirectType type : values()) {
      if (type != UNKNOWN && type.wire.equalsIgnoreCase(value)) {
        return type;
      }
    }
    return UNKNOWN;
  }

  public String wireValue() {
    return wire;
  }
}
