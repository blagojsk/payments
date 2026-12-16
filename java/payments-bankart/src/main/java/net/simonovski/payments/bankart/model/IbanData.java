package net.simonovski.payments.bankart.model;

/** SEPA mandate details. {@code mandateDate} is YYYY-MM-DD. */
public record IbanData(String iban, String bic, String mandateId, String mandateDate) {}
