package net.simonovski.payments.bankart.model;

/**
 * Declares, for card schemes, which card-on-file or recurring role a transaction plays.
 *
 * <p>The scheme rules make this load-bearing rather than informational: the wrong indicator on a
 * merchant-initiated charge is what gets a series declined.
 */
public enum TransactionIndicator {
  SINGLE("SINGLE"),
  INITIAL("INITIAL"),
  RECURRING("RECURRING"),
  CARDONFILE("CARDONFILE"),
  CARDONFILE_MERCHANT_INITIATED("CARDONFILE-MERCHANT-INITIATED"),
  MOTO("MOTO"),
  UNKNOWN("");

  private final String wire;

  TransactionIndicator(final String wire) {
    this.wire = wire;
  }

  public static TransactionIndicator fromWire(final String value) {
    if (value == null) {
      return UNKNOWN;
    }
    for (TransactionIndicator indicator : values()) {
      if (indicator != UNKNOWN && indicator.wire.equalsIgnoreCase(value)) {
        return indicator;
      }
    }
    return UNKNOWN;
  }

  public String wireValue() {
    return wire;
  }
}
