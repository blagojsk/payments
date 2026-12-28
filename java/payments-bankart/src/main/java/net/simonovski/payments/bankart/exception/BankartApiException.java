package net.simonovski.payments.bankart.exception;

/**
 * A general gateway error: the request itself was refused rather than a payment declined, or, with
 * {@link #outcomeUnknown()} true, the answer said nothing about it.
 *
 * <p>The documented shape is {@code {"success": false, "errorMessage": ..., "errorCode": ...}}, and
 * covers authentication failures, a bad signature (1004), validation errors (1002) and rate
 * limiting (1009). The docs are explicit that {@code errorMessage} is free text that may change, so
 * branch on {@link #errorCode()} and never on the message.
 */
public class BankartApiException extends BankartException {

  private final int errorCode;
  private final int httpStatus;
  private final String rawBody;
  private final boolean outcomeUnknown;

  public BankartApiException(
      final String message, final int errorCode, final int httpStatus, final String rawBody) {
    this(message, errorCode, httpStatus, rawBody, false);
  }

  public BankartApiException(
      final String message,
      final int errorCode,
      final int httpStatus,
      final String rawBody,
      final boolean outcomeUnknown) {
    super(message);
    this.errorCode = errorCode;
    this.httpStatus = httpStatus;
    this.rawBody = rawBody;
    this.outcomeUnknown = outcomeUnknown;
  }

  /** The gateway's consolidated error code, or 0 when the response carried none. */
  public int errorCode() {
    return errorCode;
  }

  /**
   * The status the response arrived under. The general error body is identical across statuses, so
   * this is what tells rate limiting (429) from a rejected credential (401) when the error code
   * alone is not enough.
   */
  public int httpStatus() {
    return httpStatus;
  }

  public String rawBody() {
    return rawBody;
  }

  /**
   * True for an answer under any status but a 4xx that states no verdict of the gateway's, and for
   * a duplicate transaction (3004) on a transaction or status call: the payment may have gone
   * through. Look the transaction up; never repeat the call blind.
   */
  public boolean outcomeUnknown() {
    return outcomeUnknown;
  }
}
