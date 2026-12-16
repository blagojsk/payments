package net.simonovski.payments.bankart.sim;

import static org.assertj.core.api.Assertions.assertThat;

import com.sun.net.httpserver.HttpServer;
import java.io.OutputStream;
import java.io.PrintStream;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.time.Clock;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import net.simonovski.payments.bankart.signing.HmacSigner;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

/**
 * The recorder's report is what a sim connector run's findings are read from, so its readings are
 * pinned against requests built here, with signatures computed by {@link HmacSigner} rather than by
 * the recorder.
 */
class CallbackRecorderTest {

  private static final String SECRET = "sim-secret";
  private static final String CONTENT_TYPE = "application/json; charset=utf-8";
  private static final Clock CLOCK =
      Clock.fixed(Instant.parse("2026-10-27T10:00:00Z"), ZoneOffset.UTC);

  private static Map<String, List<String>> headers(final String... pairs) {
    Map<String, List<String>> headers = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
    for (int i = 0; i < pairs.length; i += 2) {
      headers.put(pairs[i], List.of(pairs[i + 1]));
    }
    return headers;
  }

  @Test
  @DisplayName("a callback signed over path-and-query is reported as a match on exactly that form")
  void reportsWhichUriFormWasSigned() {
    byte[] body =
        "{\"result\":\"ERROR\",\"uuid\":\"u1\",\"transactionType\":\"DEBIT\",\"errorMessage\":\"STOLEN_CARD\",\"errorCode\":2016}"
            .getBytes(StandardCharsets.UTF_8);
    String date = HmacSigner.formatDate(CLOCK.instant());
    String signature = new HmacSigner(SECRET).sign("POST", body, CONTENT_TYPE, date, "/cb?order=1");

    String report =
        CallbackRecorder.analyse(
            "POST",
            "/cb",
            "order=1",
            headers(
                "Content-Type",
                CONTENT_TYPE,
                "Date",
                date,
                "X-Signature",
                signature,
                "Authorization",
                "Basic c2VjcmV0"),
            body,
            SECRET,
            CLOCK);

    assertThat(report)
        .contains("[Q1 JSON or XML]")
        .contains("-> JSON")
        .contains("MATCH: header X-Signature, URI /cb?order=1, body digest SHA512")
        .doesNotContain("URI /cb, body digest")
        .contains("the library's default verifier accepts it")
        .contains("[fields] errorMessage: STRING \"STOLEN_CARD\"")
        .contains("[fields] message: absent")
        .contains("[fields] referenceUuid: absent")
        .contains("message() STOLEN_CARD")
        .contains("Authorization: (redacted)")
        .doesNotContain("c2VjcmV0");
  }

  @Test
  @DisplayName("the recorder listens on the loopback address only, never on every interface")
  void listensOnLoopbackOnly(@TempDir final Path captures) throws Exception {
    SimConnectorEnvironment env =
        new SimConnectorEnvironment(
            URI.create("https://127.0.0.1/api/v3"),
            "Test Sim",
            "key",
            "user",
            "password",
            SECRET,
            null,
            captures,
            0);

    HttpServer server =
        new CallbackRecorder(env, CLOCK, new PrintStream(OutputStream.nullOutputStream())).start();
    try {
      assertThat(server.getAddress().getAddress().isLoopbackAddress()).isTrue();
      assertThat(server.getAddress().getAddress().getHostAddress()).isEqualTo("127.0.0.1");
    } finally {
      server.stop(0);
    }
  }

  @Test
  void reportsAnUnsignedCallback() {
    String report =
        CallbackRecorder.analyse(
            "POST",
            "/cb",
            null,
            headers("Content-Type", CONTENT_TYPE),
            "{\"result\":\"OK\"}".getBytes(StandardCharsets.UTF_8),
            SECRET,
            CLOCK);

    assertThat(report).contains("[Q4 signature] no header naming a signature");
  }

  @Test
  void reportsAnXmlBody() {
    String report =
        CallbackRecorder.analyse(
            "POST",
            "/cb",
            null,
            headers("Content-Type", "text/xml"),
            "<callback/>".getBytes(StandardCharsets.UTF_8),
            SECRET,
            CLOCK);

    assertThat(report).contains("-> XML").contains("not parseable as JSON");
  }

  @Test
  @DisplayName("a browser return with no body is recorded as such, not read as a callback")
  void reportsABrowserReturn() {
    String report =
        CallbackRecorder.analyse(
            "GET", "/cb/return/success", null, headers(), new byte[0], SECRET, CLOCK);

    assertThat(report).contains("[body] empty");
  }

  @Test
  @DisplayName("a body of only a no-break space is empty, as Go's TrimSpace reads it")
  void aNoBreakSpaceBodyIsEmpty() {
    String report =
        CallbackRecorder.analyse(
            "POST",
            "/cb",
            null,
            headers(),
            "\u00a0".getBytes(StandardCharsets.UTF_8),
            SECRET,
            CLOCK);

    assertThat(report).contains("[body] empty");
  }
}
