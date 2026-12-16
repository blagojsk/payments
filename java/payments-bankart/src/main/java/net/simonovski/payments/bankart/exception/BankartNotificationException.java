package net.simonovski.payments.bankart.exception;

/** A notification body could not be parsed into the documented payload. */
public class BankartNotificationException extends BankartException {

  public BankartNotificationException(final String message, final Throwable cause) {
    super(message, cause);
  }
}
