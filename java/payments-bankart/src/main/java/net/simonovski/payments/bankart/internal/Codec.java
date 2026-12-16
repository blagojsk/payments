package net.simonovski.payments.bankart.internal;

import static net.simonovski.payments.bankart.internal.Json.amount;
import static net.simonovski.payments.bankart.internal.Json.bool;
import static net.simonovski.payments.bankart.internal.Json.decimal;
import static net.simonovski.payments.bankart.internal.Json.enumValue;
import static net.simonovski.payments.bankart.internal.Json.flag;
import static net.simonovski.payments.bankart.internal.Json.integer;
import static net.simonovski.payments.bankart.internal.Json.list;
import static net.simonovski.payments.bankart.internal.Json.object;
import static net.simonovski.payments.bankart.internal.Json.objectMap;
import static net.simonovski.payments.bankart.internal.Json.rawObject;
import static net.simonovski.payments.bankart.internal.Json.string;
import static net.simonovski.payments.bankart.internal.Json.stringMap;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import net.simonovski.payments.bankart.model.CaptureRequest;
import net.simonovski.payments.bankart.model.CardData;
import net.simonovski.payments.bankart.model.ContinueScheduleRequest;
import net.simonovski.payments.bankart.model.Customer;
import net.simonovski.payments.bankart.model.DeregisterRequest;
import net.simonovski.payments.bankart.model.IbanData;
import net.simonovski.payments.bankart.model.IncrementalAuthorizationRequest;
import net.simonovski.payments.bankart.model.Option;
import net.simonovski.payments.bankart.model.OptionsRequest;
import net.simonovski.payments.bankart.model.OptionsResponse;
import net.simonovski.payments.bankart.model.PayByLink;
import net.simonovski.payments.bankart.model.PayByLinkData;
import net.simonovski.payments.bankart.model.PaymentData;
import net.simonovski.payments.bankart.model.PaymentRequest;
import net.simonovski.payments.bankart.model.PayoutRequest;
import net.simonovski.payments.bankart.model.RedirectType;
import net.simonovski.payments.bankart.model.RefundRequest;
import net.simonovski.payments.bankart.model.RegisterRequest;
import net.simonovski.payments.bankart.model.ReturnData;
import net.simonovski.payments.bankart.model.ReturnIbanData;
import net.simonovski.payments.bankart.model.ReturnPhoneData;
import net.simonovski.payments.bankart.model.ReturnType;
import net.simonovski.payments.bankart.model.ReturnWalletData;
import net.simonovski.payments.bankart.model.Schedule;
import net.simonovski.payments.bankart.model.ScheduleData;
import net.simonovski.payments.bankart.model.SchedulePeriodUnit;
import net.simonovski.payments.bankart.model.ScheduleResponse;
import net.simonovski.payments.bankart.model.ScheduleStatus;
import net.simonovski.payments.bankart.model.StartScheduleRequest;
import net.simonovski.payments.bankart.model.StatusError;
import net.simonovski.payments.bankart.model.StatusResponse;
import net.simonovski.payments.bankart.model.ThreeDSecureData;
import net.simonovski.payments.bankart.model.TransactionError;
import net.simonovski.payments.bankart.model.TransactionIndicator;
import net.simonovski.payments.bankart.model.TransactionResponse;
import net.simonovski.payments.bankart.model.TransactionType;
import net.simonovski.payments.bankart.model.UpdateScheduleRequest;
import net.simonovski.payments.bankart.model.VoidRequest;
import net.simonovski.payments.bankart.notification.ChargebackData;
import net.simonovski.payments.bankart.notification.ChargebackReversalData;
import net.simonovski.payments.bankart.notification.Notification;
import net.simonovski.payments.bankart.notification.NotificationResult;

/**
 * NOT API. The one mapping between this library's model records and Bankart's wire shapes.
 *
 * <p>Every wire name, and the order fields are written in, is that record's component order, which
 * is what the library sent when Jackson wrote its records. Where the wire name differs from the
 * component, the exception is spelled out at the line that writes or reads it.
 *
 * <p>Reading takes every component by name and ignores everything else: the docs reserve the right
 * to add fields to responses and callbacks at any time, and a client that refuses an unknown one
 * would break on a gateway upgrade it had no say in.
 */
public final class Codec {

  private Codec() {}

  /**
   * The compact JSON body for one request, exactly as it is signed and transmitted.
   *
   * <p>The value types a request nests — {@link Customer}, {@link ThreeDSecureData}, {@link
   * Schedule}, {@link PayByLink}, {@link PaymentData}, {@link IbanData} — are written the same way
   * on their own, so each one's wire shape can be asserted directly.
   *
   * @throws IllegalArgumentException for a type that is not a request, which is a bug in the caller
   */
  public static String write(final Object request) {
    return Json.write(
        switch (request) {
          case Customer v -> customer(v);
          case ThreeDSecureData v -> threeDSecure(v);
          case Schedule v -> schedule(v);
          case PayByLink v -> payByLink(v);
          case PaymentData v -> paymentData(v);
          case IbanData v -> ibanData(v);
          case PaymentRequest r -> payment(r);
          case CaptureRequest r -> capture(r);
          case VoidRequest r -> voidRequest(r);
          case RefundRequest r -> refund(r);
          case PayoutRequest r -> payout(r);
          case RegisterRequest r -> register(r);
          case DeregisterRequest r -> deregister(r);
          case IncrementalAuthorizationRequest r -> incrementalAuthorization(r);
          case StartScheduleRequest r -> startSchedule(r);
          case UpdateScheduleRequest r -> updateSchedule(r);
          case ContinueScheduleRequest r -> fields("continueDateTime", r.continueDateTime());
          case OptionsRequest r -> fields("parameters", r.parameters());
          default ->
              throw new IllegalArgumentException("not a request: " + request.getClass().getName());
        });
  }

  private static Map<String, Object> payment(final PaymentRequest r) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("merchantTransactionId", r.merchantTransactionId());
    out.put("amount", amount(r.amount()));
    out.put("currency", r.currency());
    out.put("surchargeAmount", amount(r.surchargeAmount()));
    out.put("captureInMinutes", r.captureInMinutes());
    out.put("additionalId1", r.additionalId1());
    out.put("additionalId2", r.additionalId2());
    out.put("extraData", r.extraData());
    out.put("merchantMetaData", r.merchantMetaData());
    out.put("referenceUuid", r.referenceUuid());
    out.put("successUrl", r.successUrl());
    out.put("cancelUrl", r.cancelUrl());
    out.put("errorUrl", r.errorUrl());
    out.put("callbackUrl", r.callbackUrl());
    out.put("transactionToken", r.transactionToken());
    out.put("description", r.description());
    out.put("withRegister", r.withRegister());
    out.put("transactionIndicator", wire(r.transactionIndicator()));
    out.put("customer", customer(r.customer()));
    out.put("threeDSecureData", threeDSecure(r.threeDSecureData()));
    out.put("schedule", schedule(r.schedule()));
    out.put("payByLink", payByLink(r.payByLink()));
    out.put("language", r.language());
    out.put("includeTracing", r.includeTracing());
    return out;
  }

  private static Map<String, Object> capture(final CaptureRequest r) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("merchantTransactionId", r.merchantTransactionId());
    out.put("referenceUuid", r.referenceUuid());
    out.put("amount", amount(r.amount()));
    out.put("currency", r.currency());
    out.put("additionalId1", r.additionalId1());
    out.put("additionalId2", r.additionalId2());
    out.put("extraData", r.extraData());
    out.put("merchantMetaData", r.merchantMetaData());
    out.put("description", r.description());
    return out;
  }

  private static Map<String, Object> voidRequest(final VoidRequest r) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("merchantTransactionId", r.merchantTransactionId());
    out.put("referenceUuid", r.referenceUuid());
    out.put("amount", amount(r.amount()));
    out.put("currency", r.currency());
    out.put("additionalId1", r.additionalId1());
    out.put("additionalId2", r.additionalId2());
    out.put("extraData", r.extraData());
    out.put("merchantMetaData", r.merchantMetaData());
    return out;
  }

  private static Map<String, Object> refund(final RefundRequest r) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("merchantTransactionId", r.merchantTransactionId());
    out.put("referenceUuid", r.referenceUuid());
    out.put("amount", amount(r.amount()));
    out.put("currency", r.currency());
    out.put("additionalId1", r.additionalId1());
    out.put("additionalId2", r.additionalId2());
    out.put("extraData", r.extraData());
    out.put("merchantMetaData", r.merchantMetaData());
    out.put("callbackUrl", r.callbackUrl());
    out.put("transactionToken", r.transactionToken());
    out.put("description", r.description());
    return out;
  }

  private static Map<String, Object> payout(final PayoutRequest r) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("merchantTransactionId", r.merchantTransactionId());
    out.put("amount", amount(r.amount()));
    out.put("currency", r.currency());
    out.put("referenceUuid", r.referenceUuid());
    out.put("transactionToken", r.transactionToken());
    out.put("additionalId1", r.additionalId1());
    out.put("additionalId2", r.additionalId2());
    out.put("extraData", r.extraData());
    out.put("merchantMetaData", r.merchantMetaData());
    out.put("callbackUrl", r.callbackUrl());
    out.put("description", r.description());
    out.put("customer", customer(r.customer()));
    out.put("payByLink", payByLink(r.payByLink()));
    return out;
  }

  private static Map<String, Object> register(final RegisterRequest r) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("merchantTransactionId", r.merchantTransactionId());
    out.put("additionalId1", r.additionalId1());
    out.put("additionalId2", r.additionalId2());
    out.put("extraData", r.extraData());
    out.put("merchantMetaData", r.merchantMetaData());
    out.put("successUrl", r.successUrl());
    out.put("cancelUrl", r.cancelUrl());
    out.put("errorUrl", r.errorUrl());
    out.put("callbackUrl", r.callbackUrl());
    out.put("transactionToken", r.transactionToken());
    out.put("description", r.description());
    out.put("customer", customer(r.customer()));
    out.put("threeDSecureData", threeDSecure(r.threeDSecureData()));
    out.put("schedule", schedule(r.schedule()));
    out.put("payByLink", payByLink(r.payByLink()));
    out.put("language", r.language());
    return out;
  }

  private static Map<String, Object> deregister(final DeregisterRequest r) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("merchantTransactionId", r.merchantTransactionId());
    out.put("referenceUuid", r.referenceUuid());
    out.put("tokenType", r.tokenType() == null ? null : r.tokenType().wireValue());
    out.put("additionalId1", r.additionalId1());
    out.put("additionalId2", r.additionalId2());
    out.put("extraData", r.extraData());
    out.put("merchantMetaData", r.merchantMetaData());
    return out;
  }

  private static Map<String, Object> incrementalAuthorization(
      final IncrementalAuthorizationRequest r) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("merchantTransactionId", r.merchantTransactionId());
    out.put("referenceUuid", r.referenceUuid());
    out.put("amount", amount(r.amount()));
    out.put("currency", r.currency());
    out.put("additionalId1", r.additionalId1());
    out.put("additionalId2", r.additionalId2());
    out.put("referenceSchemeLifecycleIdentifier", r.referenceSchemeLifecycleIdentifier());
    out.put("extraData", r.extraData());
    out.put("merchantMetaData", r.merchantMetaData());
    out.put("successUrl", r.successUrl());
    out.put("cancelUrl", r.cancelUrl());
    out.put("errorUrl", r.errorUrl());
    out.put("callbackUrl", r.callbackUrl());
    out.put("description", r.description());
    out.put("transactionIndicator", wire(r.transactionIndicator()));
    out.put("language", r.language());
    return out;
  }

  private static Map<String, Object> startSchedule(final StartScheduleRequest r) {
    return scheduleChange(
        r.registrationUuid(),
        r.amount(),
        r.currency(),
        r.periodLength(),
        r.periodUnit(),
        r.startDateTime(),
        r.merchantMetaData(),
        r.callbackUrl());
  }

  private static Map<String, Object> updateSchedule(final UpdateScheduleRequest r) {
    return scheduleChange(
        r.registrationUuid(),
        r.amount(),
        r.currency(),
        r.periodLength(),
        r.periodUnit(),
        r.startDateTime(),
        r.merchantMetaData(),
        r.callbackUrl());
  }

  private static Map<String, Object> scheduleChange(
      final String registrationUuid,
      final java.math.BigDecimal amount,
      final String currency,
      final Integer periodLength,
      final SchedulePeriodUnit periodUnit,
      final String startDateTime,
      final String merchantMetaData,
      final String callbackUrl) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("registrationUuid", registrationUuid);
    out.put("amount", amount(amount));
    out.put("currency", currency);
    out.put("periodLength", periodLength);
    out.put(
        "periodUnit",
        periodUnit == null || periodUnit == SchedulePeriodUnit.UNKNOWN
            ? null
            : periodUnit.wireValue());
    out.put("startDateTime", startDateTime);
    out.put("merchantMetaData", merchantMetaData);
    out.put("callbackUrl", callbackUrl);
    return out;
  }

  private static Map<String, Object> schedule(final Schedule s) {
    if (s == null) {
      return null;
    }
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("amount", amount(s.amount()));
    out.put("currency", s.currency());
    out.put("periodLength", s.periodLength());
    out.put("periodUnit", s.periodUnit() == null ? null : s.periodUnit().wireValue());
    out.put("startDateTime", s.startDateTime());
    out.put("merchantMetaData", s.merchantMetaData());
    out.put("callbackUrl", s.callbackUrl());
    return out;
  }

  private static Map<String, Object> payByLink(final PayByLink p) {
    if (p == null) {
      return null;
    }
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("sendByEmail", p.sendByEmail());
    out.put("expirationInMinute", p.expirationInMinute());
    return out;
  }

  private static Map<String, Object> threeDSecure(final ThreeDSecureData t) {
    if (t == null) {
      return null;
    }
    Map<String, Object> out = new LinkedHashMap<>();
    // "3dsecure" is the wire name; no Java identifier can carry it.
    out.put("3dsecure", t.threeDSecure() == null ? null : t.threeDSecure().wireValue());
    out.put("schemeId", t.schemeId());
    out.put("channel", t.channel());
    out.put("authenticationIndicator", t.authenticationIndicator());
    out.put("cardholderAuthenticationMethod", t.cardholderAuthenticationMethod());
    out.put("cardholderAuthenticationDateTime", t.cardholderAuthenticationDateTime());
    return out;
  }

  private static Map<String, Object> customer(final Customer c) {
    if (c == null) {
      return null;
    }
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("identification", c.identification());
    out.put("firstName", c.firstName());
    out.put("lastName", c.lastName());
    out.put("birthDate", c.birthDate());
    out.put("gender", c.gender());
    out.put("billingAddress1", c.billingAddress1());
    out.put("billingAddress2", c.billingAddress2());
    out.put("billingCity", c.billingCity());
    out.put("billingPostcode", c.billingPostcode());
    out.put("billingState", c.billingState());
    out.put("billingCountry", c.billingCountry());
    out.put("billingPhone", c.billingPhone());
    out.put("shippingFirstName", c.shippingFirstName());
    out.put("shippingLastName", c.shippingLastName());
    out.put("shippingCompany", c.shippingCompany());
    out.put("shippingAddress1", c.shippingAddress1());
    out.put("shippingAddress2", c.shippingAddress2());
    out.put("shippingCity", c.shippingCity());
    out.put("shippingPostcode", c.shippingPostcode());
    out.put("shippingState", c.shippingState());
    out.put("shippingCountry", c.shippingCountry());
    out.put("shippingPhone", c.shippingPhone());
    out.put("company", c.company());
    out.put("email", c.email());
    out.put("emailVerified", c.emailVerified());
    out.put("ipAddress", c.ipAddress());
    out.put("nationalId", c.nationalId());
    out.put("extraData", c.extraData());
    out.put("paymentData", paymentData(c.paymentData()));
    return out;
  }

  private static Map<String, Object> paymentData(final PaymentData p) {
    if (p == null) {
      return null;
    }
    return fields("ibanData", ibanData(p.ibanData()));
  }

  private static Map<String, Object> ibanData(final IbanData i) {
    if (i == null) {
      return null;
    }
    Map<String, Object> out = new LinkedHashMap<>();
    out.put("iban", i.iban());
    out.put("bic", i.bic());
    out.put("mandateId", i.mandateId());
    out.put("mandateDate", i.mandateDate());
    return out;
  }

  private static String wire(final TransactionIndicator indicator) {
    return indicator == null ? null : indicator.wireValue();
  }

  private static Map<String, Object> fields(final String key, final Object value) {
    Map<String, Object> out = new LinkedHashMap<>();
    out.put(key, value);
    return out;
  }

  /**
   * One response or callback body read as {@code type}: {@link TransactionResponse}, {@link
   * StatusResponse}, {@link ScheduleResponse}, {@link OptionsResponse} or {@link Notification}.
   *
   * @throws Json.SyntaxException for malformed JSON or a top level that is not an object
   * @throws Json.ShapeException for a document whose fields cannot be read as {@code type}
   * @throws IllegalArgumentException for a type this codec does not read
   */
  public static <T> T read(final String body, final Class<T> type) {
    Map<String, Object> json = Json.parseObject(body);
    Object read;
    if (type == TransactionResponse.class) {
      read = transactionResponse(json);
    } else if (type == StatusResponse.class) {
      read = statusResponse(json);
    } else if (type == ScheduleResponse.class) {
      read = scheduleResponse(json);
    } else if (type == OptionsResponse.class) {
      read = optionsResponse(json);
    } else if (type == Notification.class) {
      read = notification(json);
    } else {
      throw new IllegalArgumentException("not a response this codec reads: " + type.getName());
    }
    return type.cast(read);
  }

  public static TransactionResponse transactionResponse(final Map<String, Object> json) {
    return new TransactionResponse(
        flag(json, "success"),
        string(json, "uuid"),
        string(json, "purchaseId"),
        enumValue(json, "returnType", ReturnType::fromWire),
        enumValue(json, "redirectType", RedirectType::fromWire),
        string(json, "redirectUrl"),
        string(json, "redirectQRCode"),
        string(json, "htmlContent"),
        string(json, "paymentDescriptor"),
        string(json, "paymentMethod"),
        returnData(json.get("returnData")),
        object(json, "scheduleData", Codec::scheduleData),
        rawObject(json, "extraData"),
        list(json, "errors", Codec::transactionError));
  }

  private static TransactionError transactionError(final Map<String, Object> json) {
    return new TransactionError(
        string(json, "errorMessage"),
        integer(json, "errorCode", 0),
        string(json, "adapterMessage"),
        string(json, "adapterCode"));
  }

  public static StatusResponse statusResponse(final Map<String, Object> json) {
    return new StatusResponse(
        flag(json, "success"),
        string(json, "transactionStatus"),
        string(json, "uuid"),
        string(json, "referenceUuid"),
        string(json, "merchantTransactionId"),
        string(json, "purchaseId"),
        enumValue(json, "transactionType", TransactionType::fromWire),
        string(json, "paymentMethod"),
        decimal(json, "amount"),
        string(json, "currency"),
        object(json, "customer", Codec::customerRead),
        returnData(json.get("returnData")),
        // The specification never explains this map's keys, so they are passed through untouched.
        objectMap(json, "schedules", Codec::scheduleData),
        object(json, "payByLinkData", Codec::payByLinkData),
        rawObject(json, "extraData"),
        string(json, "merchantMetaData"),
        list(json, "errors", Codec::statusError));
  }

  private static StatusError statusError(final Map<String, Object> json) {
    return new StatusError(
        string(json, "message"),
        string(json, "code"),
        string(json, "adapterMessage"),
        string(json, "adapterCode"));
  }

  private static PayByLinkData payByLinkData(final Map<String, Object> json) {
    return new PayByLinkData(string(json, "expiresAt"), string(json, "cancelUrl"));
  }

  public static ScheduleResponse scheduleResponse(final Map<String, Object> json) {
    return new ScheduleResponse(
        flag(json, "success"),
        string(json, "scheduleId"),
        // The schema declares registrationId and the examples send registrationUuid: both are read.
        string(json, "registrationId"),
        string(json, "registrationUuid"),
        enumValue(json, "oldStatus", ScheduleStatus::fromWire),
        enumValue(json, "newStatus", ScheduleStatus::fromWire),
        string(json, "scheduledAt"),
        string(json, "merchantMetaData"),
        string(json, "errorMessage"),
        integer(json, "errorCode"));
  }

  private static ScheduleData scheduleData(final Map<String, Object> json) {
    return new ScheduleData(
        string(json, "scheduleId"),
        enumValue(json, "scheduleStatus", ScheduleStatus::fromWire),
        string(json, "scheduledAt"),
        string(json, "merchantMetaData"));
  }

  public static OptionsResponse optionsResponse(final Map<String, Object> json) {
    return new OptionsResponse(
        flag(json, "success"),
        options(json.get("options")),
        string(json, "error"),
        string(json, "errorMessage"));
  }

  /**
   * {@code options} is declared an array of {@code {key, value}}, and the endpoint's own 200
   * example returns a map of key to value. Both are read, in document order, and leniently: an
   * option is a label for a UI, so an odd entry becomes an empty option rather than a failed
   * lookup.
   */
  private static List<Option> options(final Object value) {
    List<Option> out = new ArrayList<>();
    if (value instanceof List<?> entries) {
      for (Object entry : entries) {
        Map<String, Object> option = entry instanceof Map<?, ?> map ? cast(map) : Map.of();
        out.add(new Option(optionText(option.get("key")), optionText(option.get("value"))));
      }
    } else if (value instanceof Map<?, ?> map) {
      Map<String, Object> options = cast(map);
      options.forEach((key, text) -> out.add(new Option(key, optionText(text))));
    }
    return out;
  }

  private static String optionText(final Object value) {
    return switch (value) {
      case null -> null;
      case String s -> s;
      case java.math.BigDecimal decimal -> decimal.toPlainString();
      case Boolean b -> b.toString();
      default -> "";
    };
  }

  /**
   * A callback. Its error fields are read under both documented names: the prose table and every
   * published example call them {@code message} and {@code code}, the OpenAPI {@code Callback}
   * schema {@code errorMessage} and {@code errorCode}. The Bankart sim connector sent the prose
   * names, with {@code code} a JSON number (observed 2026-10-28); the schema's are still read in
   * case another deployment follows it. Where both arrive, the OpenAPI name wins, because the
   * specification is the first source for this API.
   */
  public static Notification notification(final Map<String, Object> json) {
    String errorMessage = string(json, "errorMessage");
    Integer errorCode = integer(json, "errorCode");
    return new Notification(
        enumValue(json, "result", NotificationResult::fromWire),
        string(json, "uuid"),
        string(json, "merchantTransactionId"),
        string(json, "purchaseId"),
        enumValue(json, "transactionType", TransactionType::fromWire),
        string(json, "paymentMethod"),
        decimal(json, "amount"),
        string(json, "currency"),
        errorMessage != null ? errorMessage : string(json, "message"),
        errorCode != null ? errorCode : integer(json, "code"),
        string(json, "adapterMessage"),
        string(json, "adapterCode"),
        string(json, "notificationSource"),
        decimal(json, "originalAmount"),
        string(json, "originalCurrency"),
        string(json, "merchantMetaData"),
        object(json, "customer", Codec::customerRead),
        returnData(json.get("returnData")),
        object(json, "scheduleData", Codec::scheduleData),
        object(json, "chargebackData", Codec::chargebackData),
        object(json, "chargebackReversalData", Codec::chargebackReversalData),
        rawObject(json, "extraData"));
  }

  private static ChargebackData chargebackData(final Map<String, Object> json) {
    return new ChargebackData(
        string(json, "originalUuid"),
        string(json, "originalMerchantTransactionId"),
        decimal(json, "amount"),
        string(json, "currency"),
        string(json, "reason"),
        string(json, "chargebackDateTime"));
  }

  private static ChargebackReversalData chargebackReversalData(final Map<String, Object> json) {
    return new ChargebackReversalData(
        string(json, "originalUuid"),
        string(json, "originalMerchantTransactionId"),
        string(json, "chargebackUuid"),
        decimal(json, "amount"),
        string(json, "currency"),
        string(json, "reason"),
        string(json, "reversalDateTime"));
  }

  private static Customer customerRead(final Map<String, Object> json) {
    return new Customer(
        string(json, "identification"),
        string(json, "firstName"),
        string(json, "lastName"),
        string(json, "birthDate"),
        string(json, "gender"),
        string(json, "billingAddress1"),
        string(json, "billingAddress2"),
        string(json, "billingCity"),
        string(json, "billingPostcode"),
        string(json, "billingState"),
        string(json, "billingCountry"),
        string(json, "billingPhone"),
        string(json, "shippingFirstName"),
        string(json, "shippingLastName"),
        string(json, "shippingCompany"),
        string(json, "shippingAddress1"),
        string(json, "shippingAddress2"),
        string(json, "shippingCity"),
        string(json, "shippingPostcode"),
        string(json, "shippingState"),
        string(json, "shippingCountry"),
        string(json, "shippingPhone"),
        string(json, "company"),
        string(json, "email"),
        // The docs' example sends "false" as a string.
        bool(json, "emailVerified"),
        string(json, "ipAddress"),
        string(json, "nationalId"),
        stringMap(json, "extraData"),
        object(
            json,
            "paymentData",
            data -> new PaymentData(object(data, "ibanData", Codec::ibanDataRead))));
  }

  private static IbanData ibanDataRead(final Map<String, Object> json) {
    return new IbanData(
        string(json, "iban"),
        string(json, "bic"),
        string(json, "mandateId"),
        string(json, "mandateDate"));
  }

  private static final String[] CARD_WRAPPER_KEYS = {"cardData", "creditcardData"};

  /**
   * {@code returnData}: a {@code oneOf} discriminated on {@code _TYPE}, flat in callbacks. The
   * status API's own example instead nests the card under {@code creditcardData} with no
   * discriminator, so a nested card is read first and given the key it arrived under as its type. A
   * body with no usable discriminator but card-shaped fields is read as a card; anything else is
   * null rather than a guess.
   */
  private static ReturnData returnData(final Object value) {
    // Leniently: a returnData that is not an object is read as absent, not as an unreadable
    // response,
    // because the transaction it rides on is still readable without it.
    if (!(value instanceof Map<?, ?> object)) {
      return null;
    }
    Map<String, Object> json = cast(object);
    for (String key : CARD_WRAPPER_KEYS) {
      Map<String, Object> wrapped = json.get(key) instanceof Map<?, ?> map ? cast(map) : null;
      if (wrapped != null) {
        return card(wrapped, wrapped.containsKey("_TYPE") ? string(wrapped, "_TYPE") : key);
      }
    }
    if (json.get("_TYPE") instanceof String type) {
      return switch (type) {
        case "cardData" -> card(json, type);
        case "phoneData" ->
            new ReturnPhoneData(
                type,
                string(json, "phoneNumber"),
                string(json, "country"),
                string(json, "operator"));
        case "ibanData" ->
            new ReturnIbanData(
                type,
                string(json, "accountOwner"),
                string(json, "iban"),
                string(json, "bic"),
                string(json, "mandateId"),
                string(json, "mandateDate"),
                string(json, "bankName"),
                string(json, "bankBranchName"),
                string(json, "country"));
        case "walletData" ->
            new ReturnWalletData(
                type,
                string(json, "walletReferenceId"),
                string(json, "walletOwner"),
                string(json, "walletType"));
        default -> null;
      };
    }
    if (json.containsKey("lastFourDigits") || json.containsKey("cardHolder")) {
      return card(json, string(json, "_TYPE"));
    }
    return null;
  }

  private static CardData card(final Map<String, Object> json, final String type) {
    return new CardData(
        type,
        // "type" on the wire is the card brand; the variant's own type is "_TYPE".
        string(json, "type"),
        string(json, "cardHolder"),
        string(json, "expiryMonth"),
        string(json, "expiryYear"),
        string(json, "binDigits"),
        string(json, "firstSixDigits"),
        string(json, "lastFourDigits"),
        string(json, "fingerprint"),
        string(json, "threeDSecure"),
        string(json, "binBrand"),
        string(json, "binBank"),
        string(json, "binType"),
        string(json, "binLevel"),
        string(json, "binCountry"));
  }

  @SuppressWarnings("unchecked")
  private static Map<String, Object> cast(final Map<?, ?> map) {
    return (Map<String, Object>) map;
  }
}
