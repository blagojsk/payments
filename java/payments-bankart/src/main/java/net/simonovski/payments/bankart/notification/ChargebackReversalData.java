package net.simonovski.payments.bankart.notification;

import java.math.BigDecimal;

/** Details of a chargeback that was itself reversed, e.g. after a won dispute. */
public record ChargebackReversalData(
    String originalUuid,
    String originalMerchantTransactionId,
    String chargebackUuid,
    BigDecimal amount,
    String currency,
    String reason,
    String reversalDateTime) {}
