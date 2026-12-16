package net.simonovski.payments.bankart.sim;

import java.net.URI;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Locale;
import java.util.Map;
import java.util.function.Function;
import net.simonovski.payments.bankart.BankartConfig;
import net.simonovski.payments.internal.Text;

/**
 * The manual sim connector run's configuration, read from the environment and nowhere else.
 *
 * <p>Every refusal here enforces a term of CLAUDE.md's one exception to "never call a live
 * gateway": Bankart hosts its simulation connectors on the production host, so the only thing
 * standing between this harness and a production payment is that the credentials belong to a
 * connector whose name ends in "Sim". The API key itself carries no such marker, so the connector's
 * name has to be declared alongside it — a declaration, not a proof, and the reason a prod
 * connector's key must never be pasted here.
 */
record SimConnectorEnvironment(
    URI baseUrl,
    String connector,
    String apiKey,
    String username,
    String password,
    String sharedSecret,
    String callbackUrl,
    Path captureDir,
    int listenPort) {

  /**
   * Where the maintainer's Bankart sim connector lives (observed 2026-10-27); a first call confirms
   * it.
   */
  static final URI DEFAULT_BASE_URL = URI.create("https://gateway.bankart.si/api/v3");

  static final int DEFAULT_LISTEN_PORT = 8099;

  static final String BASE_URL = "BANKART_SIM_BASE_URL";
  static final String CONNECTOR = "BANKART_SIM_CONNECTOR";
  static final String API_KEY = "BANKART_SIM_API_KEY";
  static final String USERNAME = "BANKART_SIM_USERNAME";
  static final String PASSWORD = "BANKART_SIM_PASSWORD";
  static final String SHARED_SECRET = "BANKART_SIM_SHARED_SECRET";
  static final String CALLBACK_URL = "BANKART_SIM_CALLBACK_URL";
  static final String CAPTURE_DIR = "BANKART_SIM_CAPTURE_DIR";
  static final String LISTEN_PORT = "BANKART_SIM_LISTEN_PORT";

  static SimConnectorEnvironment from(final Map<String, String> env) {
    return from(env::get);
  }

  static SimConnectorEnvironment from(final Function<String, String> env) {
    // GitHub Actions sets CI; so do most other runners. A run is started by hand or not at all.
    if (present(env, "CI")) {
      throw new SimConnectorRefusal(
          "CI is set: the sim connector run is manual only and never runs in CI");
    }
    String connector = required(env, CONNECTOR);
    if (!connector.toLowerCase(Locale.ROOT).endsWith("sim")) {
      throw new SimConnectorRefusal(
          CONNECTOR
              + " is \""
              + connector
              + "\", which does not end in \"Sim\": "
              + "only a simulation connector's credentials may be used against "
              + DEFAULT_BASE_URL.getHost());
    }
    URI baseUrl =
        present(env, BASE_URL) ? parseBaseUrl(Text.trim(env.apply(BASE_URL))) : DEFAULT_BASE_URL;
    if (!"https".equalsIgnoreCase(baseUrl.getScheme())) {
      throw new SimConnectorRefusal(BASE_URL + " must be https, was " + baseUrl);
    }
    if (baseUrl.getHost() == null) {
      throw new SimConnectorRefusal(BASE_URL + " has no host: " + baseUrl);
    }
    Path captureDir =
        present(env, CAPTURE_DIR)
            ? Path.of(Text.trim(env.apply(CAPTURE_DIR)))
            : Path.of(System.getProperty("java.io.tmpdir"), "bankart-sim-captures");
    if (insideGitWorkTree(captureDir)) {
      throw new SimConnectorRefusal(
          CAPTURE_DIR
              + " "
              + captureDir
              + " is inside a git working tree: captured "
              + "traffic is never committed, so it is never written where it could be");
    }
    return new SimConnectorEnvironment(
        baseUrl,
        connector,
        required(env, API_KEY),
        required(env, USERNAME),
        required(env, PASSWORD),
        required(env, SHARED_SECRET),
        present(env, CALLBACK_URL) ? Text.trim(env.apply(CALLBACK_URL)) : null,
        captureDir,
        present(env, LISTEN_PORT)
            ? parsePort(Text.trim(env.apply(LISTEN_PORT)))
            : DEFAULT_LISTEN_PORT);
  }

  BankartConfig signedConfig() {
    return unsignedConfig().withSharedSecret(sharedSecret);
  }

  /** README open question 5 compares a signed status lookup with this one. */
  BankartConfig unsignedConfig() {
    return BankartConfig.of(baseUrl, apiKey, username, password);
  }

  String requireCallbackUrl() {
    if (callbackUrl == null) {
      throw new SimConnectorRefusal(
          CALLBACK_URL
              + " is not set: the gateway needs a public URL to deliver "
              + "the callback to, such as a tunnel to the listen command's port");
    }
    return callbackUrl;
  }

  String describe() {
    return "base URL      "
        + baseUrl
        + "\n"
        + "connector     "
        + connector
        + "\n"
        + "API key       "
        + mask(apiKey)
        + "\n"
        + "API user      "
        + username
        + "\n"
        + "callback URL  "
        + (callbackUrl == null ? "(not set)" : callbackUrl)
        + "\n"
        + "capture dir   "
        + captureDir.toAbsolutePath()
        + "\n"
        + "listen port   "
        + listenPort;
  }

  @Override
  public String toString() {
    return describe();
  }

  static boolean insideGitWorkTree(final Path dir) {
    for (Path p = dir.toAbsolutePath().normalize(); p != null; p = p.getParent()) {
      if (Files.exists(p.resolve(".git"))) {
        return true;
      }
    }
    return false;
  }

  private static URI parseBaseUrl(final String value) {
    try {
      return URI.create(value);
    } catch (IllegalArgumentException e) {
      throw new SimConnectorRefusal(BASE_URL + " is not a valid URL: " + e.getMessage());
    }
  }

  private static int parsePort(final String value) {
    final int port;
    try {
      port = Integer.parseInt(value);
    } catch (NumberFormatException e) {
      throw portRefusal(value);
    }
    if (port < 1 || port > 65535) {
      throw portRefusal(value);
    }
    return port;
  }

  private static SimConnectorRefusal portRefusal(final String value) {
    return new SimConnectorRefusal(
        LISTEN_PORT + " must be a port number from 1 to 65535, was \"" + value + "\"");
  }

  private static String mask(final String value) {
    return value.length() <= 4 ? "****" : "****" + value.substring(value.length() - 4);
  }

  private static boolean present(final Function<String, String> env, final String name) {
    String value = env.apply(name);
    return !Text.isBlank(value);
  }

  private static String required(final Function<String, String> env, final String name) {
    if (!present(env, name)) {
      throw new SimConnectorRefusal(name + " is not set");
    }
    return Text.trim(env.apply(name));
  }

  static final class SimConnectorRefusal extends RuntimeException {
    private static final long serialVersionUID = 1L;

    SimConnectorRefusal(final String message) {
      super(message);
    }
  }
}
