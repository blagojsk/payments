package net.simonovski.payments.bankart.model;

/**
 * Payment instrument details supplied server-to-server.
 *
 * <p>The API models this as a one-of; only SEPA direct debit ({@code ibanData}) is modelled here,
 * because it is the one variant the docs sanction sending without PCI scope. Card data belongs in a
 * {@code transactionToken} from payment.js, never in this object.
 */
public record PaymentData(IbanData ibanData) {

  public static PaymentData ofIban(final IbanData ibanData) {
    return new PaymentData(ibanData);
  }
}
