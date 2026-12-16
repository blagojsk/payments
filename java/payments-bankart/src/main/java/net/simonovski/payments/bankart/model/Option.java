package net.simonovski.payments.bankart.model;

/**
 * One entry of an options list: a value to send back to the gateway, and a label to show a
 * customer.
 */
public record Option(String key, String value) {}
