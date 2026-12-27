package net.simonovski.payments.bankart.sim;

import static com.github.tomakehurst.wiremock.client.WireMock.aResponse;
import static com.github.tomakehurst.wiremock.client.WireMock.get;
import static com.github.tomakehurst.wiremock.client.WireMock.post;
import static com.github.tomakehurst.wiremock.client.WireMock.urlEqualTo;
import static org.assertj.core.api.Assertions.assertThat;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.github.tomakehurst.wiremock.junit5.WireMockExtension;
import com.github.tomakehurst.wiremock.verification.LoggedRequest;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.PrintStream;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.time.Clock;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicReference;
import net.simonovski.payments.bankart.BankartClient;
import net.simonovski.payments.bankart.BankartConfig;
import net.simonovski.payments.bankart.Fixtures;
import net.simonovski.payments.bankart.sim.SimConnectorRun.Seams;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.RegisterExtension;
import org.junit.jupiter.api.io.TempDir;

/**
 * Each command of the manual run, driven against a stub gateway on loopback. The run's client
 * factory refuses to build a client for any host but loopback, so nothing here can reach {@code
 * gateway.bankart.si} or any other host.
 */
class SimConnectorRunTest {

  private static final String API_KEY = "sim-api-key-1234";
  private static final Clock CLOCK =
      Clock.fixed(Instant.parse("2026-10-27T10:00:00Z"), ZoneOffset.UTC);
  private static final String REDIRECT =
      """
      {"success":true,"uuid":"u-1","purchaseId":"p1","returnType":"REDIRECT",
       "redirectType":"fullpage","redirectUrl":"https://pay.example/r"}""";

  @RegisterExtension
  static final WireMockExtension GATEWAY =
      WireMockExtension.newInstance()
          .options(
              com.github.tomakehurst.wiremock.core.WireMockConfiguration.options()
                  .bindAddress("127.0.0.1")
                  .dynamicPort())
          .build();

  @TempDir Path captures;

  private final ByteArrayOutputStream stdout = new ByteArrayOutputStream();
  private final ByteArrayOutputStream stderr = new ByteArrayOutputStream();
  private final PrintStream out = new PrintStream(stdout, true, StandardCharsets.UTF_8);
  private final PrintStream err = new PrintStream(stderr, true, StandardCharsets.UTF_8);
  private final ObjectMapper mapper = new ObjectMapper();
  private final AtomicReference<SimConnectorEnvironment> listened = new AtomicReference<>();

  private Map<String, String> environment() {
    Map<String, String> env = new HashMap<>();
    env.put(SimConnectorEnvironment.CONNECTOR, "Example Card Sim");
    env.put(SimConnectorEnvironment.API_KEY, API_KEY);
    env.put(SimConnectorEnvironment.USERNAME, "sim-user");
    env.put(SimConnectorEnvironment.PASSWORD, "sim-password");
    env.put(SimConnectorEnvironment.SHARED_SECRET, "sim-secret");
    env.put(SimConnectorEnvironment.CAPTURE_DIR, captures.toString());
    env.put(SimConnectorEnvironment.BASE_URL, "https://127.0.0.1:" + GATEWAY.getPort() + "/api/v3");
    env.put(SimConnectorEnvironment.CALLBACK_URL, "https://tunnel.example/cb?order=1");
    env.put(SimConnectorEnvironment.LISTEN_PORT, "18099");
    return env;
  }

  private Seams loopbackOnly() {
    return new Seams(
        CLOCK,
        config -> {
          assertThat(config.baseUrl().getHost())
              .as("a sim run in a test may only build a client for loopback")
              .isEqualTo("127.0.0.1");
          BankartConfig plain =
              BankartConfig.of(
                  URI.create("http://127.0.0.1:" + GATEWAY.getPort() + "/api/v3"),
                  config.apiKey(),
                  config.username(),
                  config.password());
          return new BankartClient(
              config.signsRequests() ? plain.withSharedSecret("sim-secret") : plain);
        },
        (env, stream) -> listened.set(env));
  }

  private int run(final Map<String, String> env, final String... args) {
    return SimConnectorRun.run(args, env::get, out, err, loopbackOnly());
  }

  private String stdout() {
    return stdout.toString(StandardCharsets.UTF_8);
  }

  private String stderr() {
    return stderr.toString(StandardCharsets.UTF_8);
  }

  private static void stubPost(final String path, final String body) {
    GATEWAY.stubFor(
        post(urlEqualTo(path))
            .willReturn(
                aResponse()
                    .withStatus(200)
                    .withHeader("Content-Type", "application/json")
                    .withBody(body)));
  }

  private static List<LoggedRequest> received() {
    List<LoggedRequest> requests =
        new ArrayList<>(GATEWAY.getAllServeEvents().stream().map(e -> e.getRequest()).toList());
    Collections.reverse(requests);
    return requests;
  }

  @Test
  @DisplayName("no arguments print the usage and need no environment")
  void noArgumentsPrintTheUsage() {
    int code = SimConnectorRun.run(new String[0], name -> null, out, err, loopbackOnly());

    assertThat(code).isZero();
    assertThat(stdout()).contains("Manual Bankart sim connector run").contains("debit [amount]");
    assertThat(received()).isEmpty();
  }

  @Test
  @DisplayName("check prints the configuration with the API key masked and touches no network")
  void checkDescribesTheConfiguration() {
    int code = run(environment(), "check");

    assertThat(code).isZero();
    assertThat(stdout())
        .contains("connector     Example Card Sim")
        .contains("****1234")
        .doesNotContain(API_KEY)
        .doesNotContain("sim-password")
        .doesNotContain("sim-secret");
    assertThat(received()).isEmpty();
  }

  @Test
  @DisplayName("debit sends one signed hosted-page debit and prints what came back")
  void debitSendsASignedDebit() throws IOException {
    stubPost("/api/v3/transaction/" + API_KEY + "/debit", REDIRECT);

    int code = run(environment(), "debit", "2.50", "EUR");

    assertThat(code).isZero();
    assertThat(received()).hasSize(1);
    LoggedRequest request = received().get(0);
    assertThat(request.getHeader("X-Signature")).isNotBlank();
    JsonNode body = mapper.readTree(request.getBodyAsString());
    assertThat(body.get("merchantTransactionId").asText()).isEqualTo("sim-20261027-100000");
    assertThat(body.get("amount").asText()).isEqualTo("2.50");
    assertThat(body.get("currency").asText()).isEqualTo("EUR");
    assertThat(body.get("callbackUrl").asText()).isEqualTo("https://tunnel.example/cb?order=1");
    assertThat(body.get("successUrl").asText()).isEqualTo("https://tunnel.example/return/success");
    assertThat(stdout())
        .contains("debit 2.50 EUR as sim-20261027-100000")
        .contains("redirectUrl  https://pay.example/r");
  }

  @Test
  @DisplayName("debit without a callback URL is refused before any request")
  void debitNeedsACallbackUrl() {
    Map<String, String> env = environment();
    env.remove(SimConnectorEnvironment.CALLBACK_URL);

    int code = run(env, "debit");

    assertThat(code).isEqualTo(SimConnectorRun.FAILED);
    assertThat(stderr()).contains("Refused").contains(SimConnectorEnvironment.CALLBACK_URL);
    assertThat(received()).isEmpty();
  }

  @Test
  @DisplayName("a refusal by the gateway is the evidence: it is printed and the run still succeeds")
  void aGatewayRefusalIsPrintedNotFailed() {
    GATEWAY.stubFor(
        post(urlEqualTo("/api/v3/transaction/" + API_KEY + "/debit"))
            .willReturn(
                aResponse()
                    .withStatus(200)
                    .withHeader("Content-Type", "application/json")
                    .withBody(
                        "{\"success\":false,\"errorMessage\":\"Invalid Date header\","
                            + "\"errorCode\":1004}")));

    int code = run(environment(), "debit");

    assertThat(code).isZero();
    assertThat(stdout()).contains("refused").contains("1004");
  }

  @Test
  @DisplayName("a server error that states no verdict is not printed as a refusal")
  void aServerErrorWithoutAVerdictIsNotARefusal() {
    GATEWAY.stubFor(
        post(urlEqualTo("/api/v3/transaction/" + API_KEY + "/debit"))
            .willReturn(aResponse().withStatus(503).withBody("<html>down</html>")));

    int code = run(environment(), "debit");

    assertThat(code).isZero();
    assertThat(stdout())
        .contains("no verdict   HTTP 503, outcome unknown: ")
        .contains("raw body     <html>down</html>")
        .doesNotContain("refused");
  }

  @Test
  @DisplayName("status asks twice, signed and then unsigned")
  void statusIsSignedThenUnsigned() {
    GATEWAY.stubFor(
        get(urlEqualTo("/api/v3/status/" + API_KEY + "/getByMerchantTransactionId/sim-1"))
            .willReturn(
                aResponse()
                    .withStatus(200)
                    .withHeader("Content-Type", "application/json")
                    .withBody(Fixtures.load("status-success.json"))));

    int code = run(environment(), "status", "sim-1");

    assertThat(code).isZero();
    List<LoggedRequest> requests = received();
    assertThat(requests).hasSize(2);
    assertThat(requests.get(0).getHeader("X-Signature")).isNotBlank();
    assertThat(requests.get(1).getHeader("X-Signature")).isNull();
    assertThat(stdout()).contains("signed GET:").contains("unsigned GET:").contains("SUCCESS");
  }

  @Test
  @DisplayName("refund posts the refund of a completed debit")
  void refundPostsTheRefund() throws IOException {
    stubPost(
        "/api/v3/transaction/" + API_KEY + "/refund",
        "{\"success\":true,\"uuid\":\"u-3\",\"returnType\":\"FINISHED\"}");

    int code = run(environment(), "refund", "debit-uuid-1", "1.25", "EUR");

    assertThat(code).isZero();
    assertThat(received()).hasSize(1);
    JsonNode body = mapper.readTree(received().get(0).getBodyAsString());
    assertThat(body.get("referenceUuid").asText()).isEqualTo("debit-uuid-1");
    assertThat(body.get("amount").asText()).isEqualTo("1.25");
    assertThat(body.get("merchantTransactionId").asText()).isEqualTo("sim-refund-20261027-100000");
    assertThat(stdout()).contains("uuid         u-3");
  }

  @Test
  @DisplayName("listen hands the environment to the recorder and sends nothing to the gateway")
  void listenStartsTheRecorder() {
    int code = run(environment(), "listen");

    assertThat(code).isZero();
    assertThat(listened.get().listenPort()).isEqualTo(18099);
    assertThat(received()).isEmpty();
  }

  @Test
  @DisplayName("a wrong argument count or an unknown command is a usage error")
  void aWrongCommandIsAUsageError() {
    assertThat(run(environment(), "status")).isEqualTo(SimConnectorRun.USAGE);
    assertThat(run(environment(), "refund", "only-one")).isEqualTo(SimConnectorRun.USAGE);
    assertThat(run(environment(), "frobnicate")).isEqualTo(SimConnectorRun.USAGE);
    assertThat(stdout()).contains("Manual Bankart sim connector run");
    assertThat(received()).isEmpty();
  }

  @Test
  @DisplayName("a connector that does not end in Sim is refused before any client is built")
  void aNonSimConnectorIsRefused() {
    Map<String, String> env = environment();
    env.put(SimConnectorEnvironment.CONNECTOR, "Example Card");
    Seams neverBuilt =
        new Seams(
            CLOCK,
            config -> {
              throw new AssertionError("no client may be built for a refused environment");
            },
            (e, stream) -> {
              throw new AssertionError("no recorder may start for a refused environment");
            });

    int code = SimConnectorRun.run(new String[] {"debit"}, env::get, out, err, neverBuilt);

    assertThat(code).isEqualTo(SimConnectorRun.FAILED);
    assertThat(stderr()).contains("Refused").contains("does not end in \"Sim\"");
  }

  @Test
  @DisplayName("a listen port that is not a number is refused by name, not thrown")
  void aMalformedListenPortIsRefused() {
    Map<String, String> env = environment();
    env.put(SimConnectorEnvironment.LISTEN_PORT, "abc");

    int code = run(env, "check");

    assertThat(code).isEqualTo(SimConnectorRun.FAILED);
    assertThat(stderr()).contains("Refused").contains(SimConnectorEnvironment.LISTEN_PORT);
  }

  @Test
  @DisplayName("a malformed base URL is refused by name, not thrown")
  void aMalformedBaseUrlIsRefused() {
    Map<String, String> env = environment();
    env.put(SimConnectorEnvironment.BASE_URL, "https://bad host/api");

    int code = run(env, "check");

    assertThat(code).isEqualTo(SimConnectorRun.FAILED);
    assertThat(stderr()).contains("Refused").contains(SimConnectorEnvironment.BASE_URL);
  }
}
