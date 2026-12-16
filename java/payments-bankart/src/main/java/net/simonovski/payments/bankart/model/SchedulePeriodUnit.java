package net.simonovski.payments.bankart.model;

/**
 * How long one billing period of a schedule lasts, in units.
 *
 * <p>Four values and no more: there is no {@code HOUR}, and no unit finer than a day, so a cadence
 * shorter than daily cannot be expressed to this gateway at all.
 */
public enum SchedulePeriodUnit {
  DAY,
  WEEK,
  MONTH,
  YEAR,
  UNKNOWN;

  public static SchedulePeriodUnit fromWire(final String value) {
    if (value == null) {
      return UNKNOWN;
    }
    for (SchedulePeriodUnit unit : values()) {
      if (unit != UNKNOWN && unit.name().equalsIgnoreCase(value)) {
        return unit;
      }
    }
    return UNKNOWN;
  }

  public String wireValue() {
    return name();
  }
}
