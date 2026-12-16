package net.simonovski.payments.bankart.model;

/**
 * Resumes a paused schedule, naming the date the next charge is to fall on.
 *
 * <p>{@code continueDateTime} is required, so resuming is always a decision about when — there is
 * no "carry on from wherever you left off".
 *
 * @param continueDateTime a {@code DateTimeZone}, i.e. {@code 2026-04-14T01:00:00+00:00}
 */
public record ContinueScheduleRequest(String continueDateTime) {

  public ContinueScheduleRequest {
    PaymentRequest.requireText(continueDateTime, "continueDateTime");
  }

  public static ContinueScheduleRequest at(final String continueDateTime) {
    return new ContinueScheduleRequest(continueDateTime);
  }
}
