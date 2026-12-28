package net.simonovski.payments.bankart;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatExceptionOfType;
import static org.assertj.core.api.Assertions.catchThrowable;

import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.stream.Stream;
import net.simonovski.payments.bankart.exception.BankartApiException;
import org.junit.jupiter.api.DynamicTest;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.TestFactory;
import org.junit.jupiter.api.extension.DynamicTestInvocationContext;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.api.extension.ExtensionContext;
import org.junit.jupiter.api.extension.InvocationInterceptor;

/** Every test here makes a gateway test fail and reads what the failure then says. */
// Registered on the class, so it wraps the base class's extension and sees the failure JUnit would.
@ExtendWith(WhoAnsweredTest.DynamicTestsMustFailWithTheirOwnNote.class)
class WhoAnsweredTest extends GatewayTestBase {

  private static final String STATUS_PATH = "/api/v3/status/" + API_KEY + "/getByUuid/";

  private URI baseUrl;

  @Override
  protected URI baseUrl() {
    return baseUrl == null ? super.baseUrl() : baseUrl;
  }

  @Test
  void namesAnotherServersAnswerWhenTheTestCaughtTheException() throws IOException {
    HttpServer stranger =
        HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
    stranger.createContext(
        "/",
        exchange -> {
          byte[] body = "a stranger's page".getBytes(StandardCharsets.UTF_8);
          exchange.sendResponseHeaders(503, body.length);
          exchange.getResponseBody().write(body);
          exchange.close();
        });
    stranger.start();
    try {
      baseUrl = URI.create("http://127.0.0.1:" + stranger.getAddress().getPort() + "/api/v3");

      Throwable failure =
          catchThrowable(
              () ->
                  assertThatExceptionOfType(BankartApiException.class)
                      .isThrownBy(() -> client().statusByUuid("u-1"))
                      .satisfies(e -> assertThat(e.httpStatus()).isEqualTo(401)));

      assertThat(failure).isInstanceOf(AssertionError.class).hasNoCause();
      assertThat(noteOn(failure))
          .contains("The stub on port " + gateway.getPort() + " served []")
          .contains("The client received [" + baseUrl + "/status/")
          .contains("HTTP 503")
          .contains("a stranger's page");
    } finally {
      stranger.stop(0);
    }
  }

  @Test
  void namesWhatTheStubServedBeforeTheTestClearedItsJournal() {
    catchThrowable(() -> unsignedClient().statusByUuid("u-1"));
    gateway.resetRequests();
    catchThrowable(() -> unsignedClient().statusByUuid("u-2"));
    gateway.resetAll();

    assertThat(gateway.getAllServeEvents()).isEmpty();
    assertThat(noteOn(new AssertionError("a failing test")))
        .contains(
            "served [" + STATUS_PATH + "u-1 -> HTTP 404, " + STATUS_PATH + "u-2 -> HTTP 404]");
  }

  @TestFactory
  Stream<DynamicTest> notesOnEachDynamicTestItsOwnAnswers() {
    return Stream.of("u-1", "u-2")
        .map(uuid -> DynamicTest.dynamicTest(uuid, () -> client().statusByUuid(uuid)));
  }

  @Test
  void rethrowsTheSameFailureWhenTheNoteItselfFails() {
    Error broken = new StackOverflowError();
    WhoAnswered whoAnswered =
        new WhoAnswered(
            () -> {
              throw broken;
            });
    AssertionError failure = new AssertionError("a failing test");

    assertThat(catchThrowable(() -> whoAnswered.handleTestExecutionException(null, failure)))
        .isSameAs(failure);
    assertThat(failure.getSuppressed()).containsExactly(broken);
  }

  private String noteOn(final Throwable failure) {
    assertThat(catchThrowable(() -> whoAnswered.handleTestExecutionException(null, failure)))
        .isSameAs(failure);
    assertThat(failure.getSuppressed()).hasSize(1);
    return failure.getSuppressed()[0].getMessage();
  }

  static final class DynamicTestsMustFailWithTheirOwnNote implements InvocationInterceptor {

    @Override
    public void interceptDynamicTest(
        final Invocation<Void> invocation,
        final DynamicTestInvocationContext invocationContext,
        final ExtensionContext context) {
      Throwable failure = catchThrowable(invocation::proceed);

      assertThat(failure).isInstanceOf(BankartApiException.class);
      assertThat(failure.getSuppressed()).hasSize(1);
      assertThat(failure.getSuppressed()[0])
          .message()
          .contains("served [" + STATUS_PATH + context.getDisplayName() + " -> HTTP 404]")
          .containsPattern("received \\[\\S+/" + context.getDisplayName() + " -> HTTP 404");
    }
  }
}
