package net.simonovski.payments.bankart;

import com.github.tomakehurst.wiremock.extension.Parameters;
import com.github.tomakehurst.wiremock.extension.ServeEventListener;
import com.github.tomakehurst.wiremock.stubbing.ServeEvent;
import java.io.IOException;
import java.net.Authenticator;
import java.net.CookieHandler;
import java.net.ProxySelector;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.List;
import java.util.Optional;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.Executor;
import java.util.function.IntSupplier;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLParameters;
import org.junit.jupiter.api.extension.DynamicTestInvocationContext;
import org.junit.jupiter.api.extension.ExtensionContext;
import org.junit.jupiter.api.extension.InvocationInterceptor;
import org.junit.jupiter.api.extension.TestExecutionExceptionHandler;

/**
 * Attaches to a failing test what the stub served and what the client received, so an answer from
 * any other server shows.
 *
 * <p>Both are noted as they happen: a test may clear the stub's journal or catch the client's
 * exception before it fails.
 */
final class WhoAnswered
    implements ServeEventListener, TestExecutionExceptionHandler, InvocationInterceptor {

  private final IntSupplier stubPort;
  private final List<String> served = new CopyOnWriteArrayList<>();
  private final List<String> received = new CopyOnWriteArrayList<>();

  WhoAnswered(final IntSupplier stubPort) {
    this.stubPort = stubPort;
  }

  /** Sends through {@code delegate} and notes every answer that arrives. */
  HttpClient noting(final HttpClient delegate) {
    return new NotingHttpClient(delegate, received);
  }

  @Override
  public String getName() {
    return "who-answered";
  }

  // Not afterComplete: that runs once the client has its answer, so a failing test could miss it.
  @Override
  public void beforeResponseSent(final ServeEvent event, final Parameters parameters) {
    served.add(event.getRequest().getUrl() + " -> HTTP " + event.getResponse().getStatus());
  }

  @Override
  public void handleTestExecutionException(final ExtensionContext context, final Throwable failure)
      throws Throwable {
    throw annotated(failure);
  }

  // JUnit calls no TestExecutionExceptionHandler for a dynamic test. All the dynamic tests of one
  // factory share this instance, so each starts with nothing noted.
  @Override
  public void interceptDynamicTest(
      final Invocation<Void> invocation,
      final DynamicTestInvocationContext invocationContext,
      final ExtensionContext context)
      throws Throwable {
    served.clear();
    received.clear();
    try {
      invocation.proceed();
    } catch (Throwable failure) {
      throw annotated(failure);
    }
  }

  private Throwable annotated(final Throwable failure) {
    try {
      failure.addSuppressed(
          new AssertionError(
              "The stub on port %d served %s%nThe client received %s"
                  .formatted(stubPort.getAsInt(), served, received)));
    } catch (Throwable e) {
      failure.addSuppressed(e);
    }
    return failure;
  }

  private static final class NotingHttpClient extends HttpClient {

    private final HttpClient delegate;
    private final List<String> received;

    private NotingHttpClient(final HttpClient delegate, final List<String> received) {
      this.delegate = delegate;
      this.received = received;
    }

    @Override
    public <T> HttpResponse<T> send(
        final HttpRequest request, final HttpResponse.BodyHandler<T> bodyHandler)
        throws IOException, InterruptedException {
      HttpResponse<T> response = delegate.send(request, bodyHandler);
      received.add(
          "%s -> HTTP %d %s: %s"
              .formatted(
                  response.uri(),
                  response.statusCode(),
                  response.headers().map(),
                  response.body()));
      return response;
    }

    // BankartClient sends synchronously only; an unnoted answer must not pass unseen.
    @Override
    public <T> CompletableFuture<HttpResponse<T>> sendAsync(
        final HttpRequest request, final HttpResponse.BodyHandler<T> bodyHandler) {
      throw new UnsupportedOperationException("sendAsync is not noted");
    }

    @Override
    public <T> CompletableFuture<HttpResponse<T>> sendAsync(
        final HttpRequest request,
        final HttpResponse.BodyHandler<T> bodyHandler,
        final HttpResponse.PushPromiseHandler<T> pushPromiseHandler) {
      throw new UnsupportedOperationException("sendAsync is not noted");
    }

    @Override
    public Optional<CookieHandler> cookieHandler() {
      return delegate.cookieHandler();
    }

    @Override
    public Optional<Duration> connectTimeout() {
      return delegate.connectTimeout();
    }

    @Override
    public Redirect followRedirects() {
      return delegate.followRedirects();
    }

    @Override
    public Optional<ProxySelector> proxy() {
      return delegate.proxy();
    }

    @Override
    public SSLContext sslContext() {
      return delegate.sslContext();
    }

    @Override
    public SSLParameters sslParameters() {
      return delegate.sslParameters();
    }

    @Override
    public Optional<Authenticator> authenticator() {
      return delegate.authenticator();
    }

    @Override
    public Version version() {
      return delegate.version();
    }

    @Override
    public Optional<Executor> executor() {
      return delegate.executor();
    }
  }
}
