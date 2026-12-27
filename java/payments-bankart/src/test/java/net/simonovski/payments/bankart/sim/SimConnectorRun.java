package net.simonovski.payments.bankart.sim;

import java.io.PrintStream;
import java.math.BigDecimal;
import java.net.URI;
import java.time.Clock;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import java.util.Arrays;
import java.util.function.Function;
import net.simonovski.payments.bankart.BankartClient;
import net.simonovski.payments.bankart.BankartConfig;
import net.simonovski.payments.bankart.exception.BankartApiException;
import net.simonovski.payments.bankart.exception.BankartException;
import net.simonovski.payments.bankart.model.Customer;
import net.simonovski.payments.bankart.model.PaymentRequest;
import net.simonovski.payments.bankart.model.RefundRequest;
import net.simonovski.payments.bankart.model.StatusResponse;
import net.simonovski.payments.bankart.model.TransactionResponse;
import net.simonovski.payments.bankart.sim.SimConnectorEnvironment.SimConnectorRefusal;

/**
 * The manual Bankart sim connector run: the one thing in this repository permitted to call {@code
 * gateway.bankart.si}, and only with the Bankart sim connector's credentials (see CLAUDE.md, "Never
 * call a live gateway").
 *
 * <p>It lives in test sources so {@code ./mvnw verify} keeps it compiling against the current API,
 * and its name matches none of surefire's test patterns, so no build ever executes it. The run
 * checklist — which command settles which README open question — is {@code docs/sim-connector.md}.
 */
public final class SimConnectorRun {

  private static final DateTimeFormatter ID_STAMP =
      DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss").withZone(ZoneOffset.UTC);

  static final int DONE = 0;
  static final int FAILED = 1;
  static final int USAGE = 2;

  /** Starts the listen command's recorder and blocks until the process is stopped. */
  @FunctionalInterface
  interface Listener {
    void listen(SimConnectorEnvironment env, PrintStream out) throws Exception;
  }

  /**
   * The seams of a run. The real ones are the wall clock, a client for the configuration it is
   * given and a blocking recorder; a test substitutes a client for a loopback gateway.
   */
  record Seams(Clock clock, Function<BankartConfig, BankartClient> clients, Listener listener) {

    static Seams real() {
      return new Seams(
          Clock.systemUTC(),
          BankartClient::new,
          (env, out) -> new CallbackRecorder(env, Clock.systemUTC(), out).serve());
    }
  }

  private SimConnectorRun() {}

  /** Only wires the process to {@link #run}. */
  public static void main(final String[] args) {
    System.exit(run(args, System::getenv, System.out, System.err, Seams.real()));
  }

  /**
   * The whole of the command line except the wiring of the process. No arguments print the usage
   * and need no credentials; anything else reads the environment first, so a refusal (CI set, a
   * connector that does not end in "Sim", a capture directory inside a git working tree, a missing
   * credential) stops the run before it can touch the network. Exit codes: 0 done, 1 refused or
   * failed, 2 usage.
   */
  static int run(
      final String[] args,
      final Function<String, String> environment,
      final PrintStream out,
      final PrintStream err,
      final Seams seams) {
    if (args.length == 0) {
      usage(out);
      return DONE;
    }
    SimConnectorEnvironment env;
    try {
      env = SimConnectorEnvironment.from(environment);
    } catch (SimConnectorRefusal e) {
      err.println("Refused: " + e.getMessage());
      return FAILED;
    }
    String[] rest = Arrays.copyOfRange(args, 1, args.length);
    try {
      switch (args[0]) {
        case "check" -> out.println(env.describe());
        case "listen" -> seams.listener().listen(env, out);
        case "debit" -> debit(env, rest, out, seams);
        case "status" -> {
          if (rest.length != 1) {
            return usageError(out);
          }
          status(env, rest[0], out, seams);
        }
        case "refund" -> {
          if (rest.length != 3) {
            return usageError(out);
          }
          refund(env, rest, out, seams);
        }
        default -> {
          return usageError(out);
        }
      }
      return DONE;
    } catch (SimConnectorRefusal | IllegalArgumentException e) {
      err.println("Refused: " + e.getMessage());
      return FAILED;
    } catch (Exception e) {
      err.println("Error: " + e.getMessage());
      return FAILED;
    }
  }

  private static int usageError(final PrintStream out) {
    usage(out);
    return USAGE;
  }

  /**
   * README open questions 2, 3 and 6, and the base URL: a signed POST the gateway accepts settles
   * them.
   */
  private static void debit(
      final SimConnectorEnvironment env,
      final String[] args,
      final PrintStream out,
      final Seams seams) {
    BigDecimal amount = new BigDecimal(args.length > 0 ? args[0] : "1.00");
    String currency = args.length > 1 ? args[1] : "EUR";
    String callbackUrl = env.requireCallbackUrl();
    // The callback URL carries a query string on purpose (README question 4); the browser returns
    // must not
    // be appended after it, so they hang off the bare origin and land on the recorder as
    // empty-bodied GETs.
    URI callback = URI.create(callbackUrl);
    String origin = callback.getScheme() + "://" + callback.getRawAuthority();
    String merchantTransactionId = "sim-" + ID_STAMP.format(seams.clock().instant());
    PaymentRequest request =
        PaymentRequest.builder(merchantTransactionId, amount, currency)
            .callbackUrl(callbackUrl)
            .successUrl(origin + "/return/success")
            .cancelUrl(origin + "/return/cancel")
            .errorUrl(origin + "/return/error")
            .description("payments library sim connector run")
            .language("en")
            // The Bankart sim connector refuses a debit without these (error 1002, observed
            // 2026-10-28): they are the
            // EMV 3-D Secure fields the onboarding guide's section 3.4 lists. Placeholder values,
            // shaped like
            // the guide's own JSON examples, and no real person's data.
            .customer(
                Customer.builder()
                    .firstName("Sim")
                    .lastName("Run")
                    .billingAddress1("Test Street 1")
                    .billingCity("Skopje")
                    .billingPostcode("1000")
                    .billingCountry("MK")
                    .email("sim-run@example.com")
                    .build())
            .build();
    out.println("debit " + amount + " " + currency + " as " + merchantTransactionId);
    report(
        out,
        () -> {
          TransactionResponse response = seams.clients().apply(env.signedConfig()).debit(request);
          out.println("success      " + response.success());
          out.println("returnType   " + response.returnType());
          out.println("uuid         " + response.uuid());
          out.println("redirectUrl  " + response.redirectUrl());
          if (response.errors() != null)
            response
                .errors()
                .forEach(
                    e ->
                        out.println(
                            "error        "
                                + e.errorCode()
                                + " "
                                + e.errorMessage()
                                + " / adapter "
                                + e.adapterCode()
                                + " "
                                + e.adapterMessage()));
          out.println("-> open redirectUrl, pay with a Bankart test card, then watch the listener");
        });
  }

  /**
   * README open question 5: the same lookup signed and unsigned, two of the five lookups a minute
   * allowed.
   */
  private static void status(
      final SimConnectorEnvironment env,
      final String merchantTransactionId,
      final PrintStream out,
      final Seams seams) {
    out.println("signed GET:");
    report(
        out,
        () ->
            printStatus(
                out,
                seams
                    .clients()
                    .apply(env.signedConfig())
                    .statusByMerchantTransactionId(merchantTransactionId)));
    out.println("unsigned GET:");
    report(
        out,
        () ->
            printStatus(
                out,
                seams
                    .clients()
                    .apply(env.unsignedConfig())
                    .statusByMerchantTransactionId(merchantTransactionId)));
  }

  /** The refund's own callback answers whether a callback carries referenceUuid. */
  private static void refund(
      final SimConnectorEnvironment env,
      final String[] args,
      final PrintStream out,
      final Seams seams) {
    String merchantTransactionId = "sim-refund-" + ID_STAMP.format(seams.clock().instant());
    RefundRequest base =
        RefundRequest.of(merchantTransactionId, args[0], new BigDecimal(args[1]), args[2]);
    RefundRequest request =
        new RefundRequest(
            base.merchantTransactionId(),
            base.referenceUuid(),
            base.amount(),
            base.currency(),
            null,
            null,
            null,
            null,
            env.requireCallbackUrl(),
            null,
            "payments library sim connector run");
    out.println(
        "refund " + args[1] + " " + args[2] + " of " + args[0] + " as " + merchantTransactionId);
    report(
        out,
        () -> {
          TransactionResponse response = seams.clients().apply(env.signedConfig()).refund(request);
          out.println("success      " + response.success());
          out.println("returnType   " + response.returnType());
          out.println("uuid         " + response.uuid());
          if (response.errors() != null)
            response
                .errors()
                .forEach(
                    e -> out.println("error        " + e.errorCode() + " " + e.errorMessage()));
        });
  }

  private static void printStatus(final PrintStream out, final StatusResponse status) {
    out.println("  success            " + status.success());
    out.println("  transactionStatus  " + status.transactionStatus());
    out.println("  uuid               " + status.uuid());
    out.println("  referenceUuid      " + status.referenceUuid());
    if (status.errors() != null)
      status
          .errors()
          .forEach(e -> out.println("  error              " + e.code() + " " + e.message()));
  }

  /**
   * A refused request is the evidence, not a failure of the run: an {@code errorCode} 1004 is the
   * gateway saying the signature was wrong, and that is exactly what a signing question wants to
   * hear.
   */
  private static void report(final PrintStream out, final Runnable call) {
    try {
      call.run();
    } catch (BankartApiException e) {
      out.println(
          e.outcomeUnknown()
              ? "no verdict   HTTP " + e.httpStatus() + ", outcome unknown: " + e.getMessage()
              : "refused      HTTP "
                  + e.httpStatus()
                  + ", errorCode "
                  + e.errorCode()
                  + ": "
                  + e.getMessage());
      out.println("raw body     " + e.rawBody());
    } catch (BankartException e) {
      out.println("failed       " + e.getClass().getSimpleName() + ": " + e.getMessage());
    }
  }

  private static void usage(final PrintStream out) {
    out.println(
        """
                Manual Bankart sim connector run. Bankart sim connector credentials only; never in CI.
                Environment: %s (must end in "Sim"), %s, %s, %s, %s;
                optional %s (default %s), %s, %s, %s.

                  check                                   print the resolved configuration, no network
                  listen                                  record callbacks on the listen port
                  debit [amount] [currency]               start a hosted-page debit (default 1.00 EUR)
                  status <merchantTransactionId>          signed, then unsigned, status lookup
                  refund <debitUuid> <amount> <currency>  refund a completed debit

                The run checklist is docs/sim-connector.md."""
            .formatted(
                SimConnectorEnvironment.CONNECTOR,
                SimConnectorEnvironment.API_KEY,
                SimConnectorEnvironment.USERNAME,
                SimConnectorEnvironment.PASSWORD,
                SimConnectorEnvironment.SHARED_SECRET,
                SimConnectorEnvironment.BASE_URL,
                SimConnectorEnvironment.DEFAULT_BASE_URL,
                SimConnectorEnvironment.CALLBACK_URL,
                SimConnectorEnvironment.CAPTURE_DIR,
                SimConnectorEnvironment.LISTEN_PORT));
  }
}
