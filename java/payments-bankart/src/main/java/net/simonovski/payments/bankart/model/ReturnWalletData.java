package net.simonovski.payments.bankart.model;

/**
 * The wallet variant of {@code returnData} — PayPal and the like.
 *
 * @param type the discriminator the gateway sends as {@code _TYPE}, i.e. {@code walletData}
 */
public record ReturnWalletData(
    String type, String walletReferenceId, String walletOwner, String walletType)
    implements ReturnData {}
