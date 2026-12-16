package net.simonovski.payments.bankart.sim;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.io.PrintStream;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Clock;
import java.time.Duration;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.atomic.AtomicInteger;
import net.simonovski.payments.bankart.exception.BankartException;
import net.simonovski.payments.bankart.notification.Notification;
import net.simonovski.payments.bankart.notification.NotificationParser;
import net.simonovski.payments.bankart.notification.NotificationVerifier;
import net.simonovski.payments.bankart.signing.BodyDigest;
import net.simonovski.payments.bankart.signing.SignedRequest;
import net.simonovski.payments.internal.Text;

/**
 * Records whatever arrives at the callback URL and reports what it settles.
 *
 * <p>It is a probe, not a consumer. It answers {@code OK} to everything, verified or not, because
 * the point is to observe the gateway's behaviour without a retry storm — the opposite of what a
 * real consumer must do, which is to acknowledge only a verified, durably recorded notification.
 */
final class CallbackRecorder {

  private static final DateTimeFormatter FILE_STAMP =
      DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss-SSS").withZone(ZoneOffset.UTC);

  /**
   * Wide enough that a slow sim connector delivery is still checked for its signature: the date
   * window is a separate question, reported on its own, and should not hide whether the signature
   * itself matches.
   */
  private static final Duration SIGNATURE_PROBE_SKEW = Duration.ofDays(1);

  /**
   * What {@code new NotificationVerifier(secret)} applies — "as delivered" means under the real
   * window.
   */
  private static final Duration LIBRARY_DEFAULT_SKEW = Duration.ofSeconds(60);

  private static final List<String> FIELDS_OF_INTEREST =
      List.of(
          "message",
          "code",
          "errorMessage",
          "errorCode",
          "referenceUuid",
          "referenceTransactionId",
          "transactionType",
          "amount",
          "returnData");

  private static final InetAddress LOOPBACK = InetAddress.ofLiteral("127.0.0.1");

  private final SimConnectorEnvironment env;
  private final Clock clock;
  private final PrintStream out;
  private final AtomicInteger sequence = new AtomicInteger();

  CallbackRecorder(final SimConnectorEnvironment env, final Clock clock, final PrintStream out) {
    this.env = env;
    this.clock = clock;
    this.out = out;
  }

  HttpServer start() throws IOException {
    Files.createDirectories(env.captureDir());
    HttpServer server = HttpServer.create(new InetSocketAddress(LOOPBACK, env.listenPort()), 0);
    server.createContext("/", this::handle);
    server.start();
    out.println(
        "Listening on port "
            + server.getAddress().getPort()
            + "; captures go to "
            + env.captureDir().toAbsolutePath()
            + ". Ctrl-C to stop.");
    return server;
  }

  void serve() throws IOException, InterruptedException {
    start();
    Thread.currentThread().join();
  }

  private void handle(final HttpExchange exchange) throws IOException {
    byte[] body;
    try (InputStream in = exchange.getRequestBody()) {
      body = in.readAllBytes();
    }
    URI uri = exchange.getRequestURI();
    String report =
        analyse(
            exchange.getRequestMethod(),
            uri.getRawPath(),
            uri.getRawQuery(),
            headers(exchange),
            body,
            env.sharedSecret(),
            clock);

    Path file =
        env.captureDir()
            .resolve(
                FILE_STAMP.format(clock.instant()) + "-" + sequence.incrementAndGet() + ".txt");
    Files.writeString(
        file,
        report + "\n--- raw body ---\n" + new String(body, StandardCharsets.UTF_8),
        StandardCharsets.UTF_8);
    out.println(report);
    out.println("(captured to " + file.toAbsolutePath() + ")\n");

    byte[] ok = Notification.ACKNOWLEDGEMENT.getBytes(StandardCharsets.UTF_8);
    exchange.sendResponseHeaders(200, ok.length);
    try (OutputStream out = exchange.getResponseBody()) {
      out.write(ok);
    }
  }

  private static Map<String, List<String>> headers(final HttpExchange exchange) {
    Map<String, List<String>> headers = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
    exchange.getRequestHeaders().forEach((name, values) -> headers.put(name, List.copyOf(values)));
    return headers;
  }

  /** One request, read for every README open question a callback can answer. */
  static String analyse(
      final String method,
      final String rawPath,
      final String rawQuery,
      final Map<String, List<String>> headers,
      final byte[] body,
      final String sharedSecret,
      final Clock clock) {
    StringBuilder out = new StringBuilder();
    String pathAndQuery = rawQuery == null ? rawPath : rawPath + "?" + rawQuery;
    out.append("=== ")
        .append(method)
        .append(' ')
        .append(pathAndQuery)
        .append(" at ")
        .append(clock.instant())
        .append(" ===\n");
    headers.forEach(
        (name, values) ->
            out.append("header ")
                .append(name)
                .append(": ")
                .append(isSecretHeader(name) ? "(redacted)" : String.join(", ", values))
                .append('\n'));

    String text = Text.trim(new String(body, StandardCharsets.UTF_8));
    if (text.isEmpty()) {
      out.append("[body] empty: a browser return, or something other than a callback\n");
      return out.toString();
    }
    out.append("[Q1 JSON or XML] Content-Type ")
        .append(first(headers, "Content-Type"))
        .append("; body starts with '")
        .append(text.charAt(0))
        .append("' -> ")
        .append(text.charAt(0) == '<' ? "XML" : text.charAt(0) == '{' ? "JSON" : "neither")
        .append('\n');

    signature(out, method, rawPath, pathAndQuery, headers, body, sharedSecret, clock);
    fields(out, text);
    return out.toString();
  }

  private static void signature(
      final StringBuilder out,
      final String method,
      final String rawPath,
      final String pathAndQuery,
      final Map<String, List<String>> headers,
      final byte[] body,
      final String sharedSecret,
      final Clock clock) {
    List<String> candidates = new ArrayList<>();
    headers.forEach(
        (name, values) -> {
          if (name.toLowerCase(Locale.ROOT).contains("signature")) {
            candidates.add(name);
          }
        });
    if (candidates.isEmpty()) {
      out.append("[Q4 signature] no header naming a signature; headers were ")
          .append(headers.keySet())
          .append(" -> unsigned, or carried somewhere this probe does not look\n");
      return;
    }
    String xDate = first(headers, "X-Date");
    String date = xDate != null ? xDate : first(headers, "Date");
    out.append("[Q4 signature] date component from ")
        .append(xDate != null ? "X-Date" : "Date")
        .append(": ")
        .append(date)
        .append('\n');
    if (date == null) {
      out.append("[Q4 signature] no Date or X-Date, so nothing can be verified\n");
      return;
    }
    // A missing Content-Type is signed as the empty string, which is what the gateway would have
    // had.
    String contentType =
        first(headers, "Content-Type") == null ? "" : first(headers, "Content-Type");
    boolean anyMatch = false;
    for (String header : candidates) {
      String presented = first(headers, header);
      for (String uri : List.of(pathAndQuery, rawPath)) {
        for (BodyDigest digest : BodyDigest.values()) {
          NotificationVerifier verifier =
              new NotificationVerifier(sharedSecret, digest, SIGNATURE_PROBE_SKEW, clock);
          try {
            verifier.verify(new SignedRequest(method, body, contentType, date, uri), presented);
            out.append("[Q4 signature] MATCH: header ")
                .append(header)
                .append(", URI ")
                .append(uri)
                .append(", body digest ")
                .append(digest)
                .append('\n');
            anyMatch = true;
          } catch (RuntimeException e) {
            // not this combination; every one is tried and only matches are reported
          }
        }
        if (uri.equals(rawPath)) {
          break;
        }
      }
    }
    if (!anyMatch) {
      out.append("[Q4 signature] no combination of ")
          .append(candidates)
          .append(" x {path-and-query, path} x ")
          .append(List.of(BodyDigest.values()))
          .append(" verified\n");
    }
    try {
      NotificationVerifier strict =
          new NotificationVerifier(sharedSecret, BodyDigest.SHA512, LIBRARY_DEFAULT_SKEW, clock);
      strict.verify(
          new SignedRequest(method, body, contentType, date, pathAndQuery),
          first(headers, NotificationVerifier.SIGNATURE_HEADER));
      out.append("[Q4 signature] the library's default verifier accepts it as delivered\n");
    } catch (RuntimeException e) {
      out.append("[Q4 signature] the library's default verifier rejects it: ")
          .append(e.getMessage())
          .append('\n');
    }
  }

  private static void fields(final StringBuilder out, final String text) {
    JsonNode json;
    try {
      json = new ObjectMapper().readTree(text);
    } catch (IOException e) {
      out.append("[fields] not parseable as JSON: ").append(e.getMessage()).append('\n');
      return;
    }
    for (String field : FIELDS_OF_INTEREST) {
      JsonNode node = json.get(field);
      out.append("[fields] ")
          .append(field)
          .append(": ")
          .append(node == null ? "absent" : node.getNodeType() + " " + abbreviate(node.toString()))
          .append('\n');
    }
    out.append("[fields] all top-level keys: ");
    List<String> keys = new ArrayList<>();
    json.fieldNames().forEachRemaining(keys::add);
    out.append(keys).append('\n');
    try {
      Notification parsed = new NotificationParser().parse(text);
      out.append("[parser] library reads it: result ")
          .append(parsed.result())
          .append(", type ")
          .append(parsed.transactionType())
          .append(", message() ")
          .append(parsed.message())
          .append(", code() ")
          .append(parsed.code())
          .append('\n');
    } catch (BankartException e) {
      out.append("[parser] library rejects it: ").append(e.getMessage()).append('\n');
    }
  }

  private static boolean isSecretHeader(final String name) {
    return name.equalsIgnoreCase("Authorization");
  }

  private static String first(final Map<String, List<String>> headers, final String name) {
    List<String> values = headers.get(name);
    return values == null || values.isEmpty() ? null : values.get(0);
  }

  private static String abbreviate(final String value) {
    return value.length() <= 200 ? value : value.substring(0, 200) + "...";
  }
}
