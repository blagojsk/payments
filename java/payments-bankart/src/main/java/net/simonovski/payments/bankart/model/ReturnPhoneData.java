package net.simonovski.payments.bankart.model;

/**
 * The phone variant of {@code returnData} — a carrier-billed payment.
 *
 * @param type the discriminator the gateway sends as {@code _TYPE}, i.e. {@code phoneData}
 */
public record ReturnPhoneData(String type, String phoneNumber, String country, String operator)
    implements ReturnData {}
