package net.simonovski.payments.bankart.notification;

/** The {@code result} field of a status notification. */
public enum NotificationResult {
  OK,
  PENDING,
  ERROR,
  UNKNOWN;

  public static NotificationResult fromWire(final String value) {
    if (value == null) {
      return UNKNOWN;
    }
    for (NotificationResult result : values()) {
      if (result != UNKNOWN && result.name().equalsIgnoreCase(value)) {
        return result;
      }
    }
    return UNKNOWN;
  }

  public String wireValue() {
    return name();
  }
}
