package net.simonovski.payments.bankart.sim;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.HashMap;
import java.util.Map;
import net.simonovski.payments.bankart.sim.SimConnectorEnvironment.SimConnectorRefusal;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

/**
 * The guards are the terms of CLAUDE.md's exception to "never call a live gateway", so each one is
 * pinned. Nothing here touches the network.
 */
class SimConnectorEnvironmentTest {

  @TempDir Path outsideAnyRepo;

  private Map<String, String> complete() {
    Map<String, String> env = new HashMap<>();
    env.put(SimConnectorEnvironment.CONNECTOR, "Example Card Sim");
    env.put(SimConnectorEnvironment.API_KEY, "sim-api-key-1234");
    env.put(SimConnectorEnvironment.USERNAME, "sim-user");
    env.put(SimConnectorEnvironment.PASSWORD, "sim-password");
    env.put(SimConnectorEnvironment.SHARED_SECRET, "sim-secret");
    env.put(SimConnectorEnvironment.CAPTURE_DIR, outsideAnyRepo.toString());
    return env;
  }

  @Test
  void readsACompleteEnvironment() {
    SimConnectorEnvironment env = SimConnectorEnvironment.from(complete());

    assertThat(env.baseUrl()).isEqualTo(SimConnectorEnvironment.DEFAULT_BASE_URL);
    assertThat(env.listenPort()).isEqualTo(SimConnectorEnvironment.DEFAULT_LISTEN_PORT);
    assertThat(env.signedConfig().signsRequests()).isTrue();
    assertThat(env.unsignedConfig().signsRequests()).isFalse();
  }

  @Test
  @DisplayName("a connector whose name does not end in Sim is refused")
  void refusesANonSimConnector() {
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.CONNECTOR, "Example Card");

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining("does not end in \"Sim\"");
  }

  @Test
  @DisplayName("a run under CI is refused, whatever the credentials")
  void refusesToRunInCi() {
    Map<String, String> env = complete();
    env.put("CI", "true");

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining("never runs in CI");
  }

  @Test
  void refusesAMissingCredential() {
    Map<String, String> env = complete();
    env.remove(SimConnectorEnvironment.SHARED_SECRET);

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining(SimConnectorEnvironment.SHARED_SECRET);
  }

  @Test
  void refusesAPlainHttpBaseUrl() {
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.BASE_URL, "http://gateway.bankart.si/api/v3");

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class);
  }

  @Test
  @DisplayName("captured traffic is never written inside a git working tree")
  void refusesACaptureDirInsideAGitWorkTree() throws Exception {
    Path repo = Files.createDirectories(outsideAnyRepo.resolve("repo"));
    Files.createDirectory(repo.resolve(".git"));
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.CAPTURE_DIR, repo.resolve("captures").toString());

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining("git working tree");
  }

  @Test
  void debitAndRefundNeedACallbackUrl() {
    SimConnectorEnvironment env = SimConnectorEnvironment.from(complete());

    assertThatThrownBy(env::requireCallbackUrl)
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining(SimConnectorEnvironment.CALLBACK_URL);
  }

  @Test
  @DisplayName("neither the description nor toString prints a password, secret or whole API key")
  void neverPrintsSecrets() {
    SimConnectorEnvironment env = SimConnectorEnvironment.from(complete());

    assertThat(env.toString())
        .doesNotContain("sim-password")
        .doesNotContain("sim-secret")
        .doesNotContain("sim-api-key-1234")
        .contains("****1234");
  }

  @Test
  @DisplayName("a no-break space around the connector name is trimmed, as Go's TrimSpace does")
  void trimsANoBreakSpaceAroundTheConnectorName() {
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.CONNECTOR, "Example Card Sim\u00a0");

    assertThat(SimConnectorEnvironment.from(env).toString()).contains("Example Card Sim");
  }

  @Test
  @DisplayName(
      "a file separator alone is a present credential, as Go's IsSpace does not call it space")
  void aFileSeparatorAloneCountsAsPresent() {
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.API_KEY, "\u001c");

    assertThat(SimConnectorEnvironment.from(env).toString()).contains("****");
  }

  @Test
  @DisplayName("a file separator alone in CI counts as CI being set")
  void aFileSeparatorAloneInCiRefuses() {
    Map<String, String> env = complete();
    env.put("CI", "\u001c");

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining("CI is set");
  }

  @Test
  @DisplayName("a no-break space alone is a missing credential")
  void aNoBreakSpaceAloneIsMissing() {
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.API_KEY, "\u00a0");

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining(SimConnectorEnvironment.API_KEY);
  }

  @ParameterizedTest
  @ValueSource(strings = {" ", "\u00a0", "\u3000", "\u00a0 "})
  @DisplayName("white space around an optional value is trimmed as Go's TrimSpace does")
  void trimsGoWhiteSpaceAroundEveryOptionalValue(final String padding) {
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.BASE_URL, "https://sim.example/api/v3" + padding);
    env.put(SimConnectorEnvironment.CAPTURE_DIR, outsideAnyRepo + padding);
    env.put(SimConnectorEnvironment.CALLBACK_URL, padding + "https://tunnel.example/cb" + padding);
    env.put(SimConnectorEnvironment.LISTEN_PORT, padding + "8080" + padding);

    SimConnectorEnvironment read = SimConnectorEnvironment.from(env);

    assertThat(read.baseUrl()).hasToString("https://sim.example/api/v3");
    assertThat(read.captureDir()).isEqualTo(outsideAnyRepo);
    assertThat(read.callbackUrl()).isEqualTo("https://tunnel.example/cb");
    assertThat(read.listenPort()).isEqualTo(8080);
  }

  @ParameterizedTest
  @ValueSource(
      strings = {
        SimConnectorEnvironment.BASE_URL,
        SimConnectorEnvironment.CAPTURE_DIR,
        SimConnectorEnvironment.CALLBACK_URL,
        SimConnectorEnvironment.LISTEN_PORT
      })
  @DisplayName(
      "an optional value of only a no-break space is absent, as Go's TrimSpace leaves it empty")
  void aNoBreakSpaceAloneLeavesAnOptionalValueAtItsDefault(final String name) {
    Map<String, String> env = complete();
    env.put(name, "\u00a0");

    SimConnectorEnvironment read = SimConnectorEnvironment.from(env);

    assertThat(read.baseUrl()).isEqualTo(SimConnectorEnvironment.DEFAULT_BASE_URL);
    assertThat(read.listenPort()).isEqualTo(SimConnectorEnvironment.DEFAULT_LISTEN_PORT);
    assertThat(read.callbackUrl()).isNull();
    assertThat(read.captureDir())
        .isEqualTo(
            SimConnectorEnvironment.CAPTURE_DIR.equals(name)
                ? Path.of(System.getProperty("java.io.tmpdir"), "bankart-sim-captures")
                : outsideAnyRepo);
  }

  @ParameterizedTest
  @ValueSource(strings = {"abc", "0", "65536", "-1"})
  void refusesAListenPortThatIsNotAPortNumber(final String port) {
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.LISTEN_PORT, port);

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining(SimConnectorEnvironment.LISTEN_PORT);
  }

  @ParameterizedTest
  @ValueSource(strings = {"https://bad host/api", "https:///api"})
  void refusesABaseUrlThatIsNotAUrlOrHasNoHost(final String url) {
    Map<String, String> env = complete();
    env.put(SimConnectorEnvironment.BASE_URL, url);

    assertThatThrownBy(() -> SimConnectorEnvironment.from(env))
        .isInstanceOf(SimConnectorRefusal.class)
        .hasMessageContaining(SimConnectorEnvironment.BASE_URL);
  }
}
