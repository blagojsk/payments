package net.simonovski.payments.bankart.model;

/** Which stored token a deregister removes. The gateway defaults to {@link #ALL}. */
public enum TokenType {
  ALL,
  PAN,
  NT;

  public String wireValue() {
    return name();
  }
}
