package net.simonovski.payments.bankart.signing;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatIllegalArgumentException;
import static org.assertj.core.api.Assertions.assertThatNullPointerException;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import net.simonovski.payments.bankart.Fixtures;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/**
 * The signature is the one part of this library that cannot be debugged from the outside: the
 * gateway's answer to a wrong one is "1004 Invalid signature" and nothing else. So these tests pin
 * the documented vector, and each deviation the documentation itself contains.
 *
 * <p>The expected values are a synthetic vector computed independently in Python. Reproducing the
 * gateway's own published example the same way, before this class existed, is what established that
 * two of the doc's stated inputs are not the inputs it actually used; that example is not copied
 * here.
 */
class HmacSignerTest {

  /**
   * The vector lives in testdata/bankart/signing-vectors.json, read by the Go tests as well, so the
   * two implementations are held to the same bytes.
   */
  private static final JsonNode VECTOR = vector();

  private static final String SHARED_SECRET = VECTOR.get("sharedSecret").asText();
  private static final String CONTENT_TYPE = VECTOR.get("contentType").asText();
  private static final String DATE = VECTOR.get("date").asText();

  /** As transmitted. The docs display this pretty-printed, but hash the compact form. */
  private static final String BODY = VECTOR.get("body").asText();

  private static final String BODY_SHA512 = VECTOR.get("bodySha512Hex").asText();

  /** The API key substituted, which is what the gateway's signature is computed over. */
  private static final String REQUEST_URI = VECTOR.get("requestUri").asText();

  private static final String EXPECTED_SIGNATURE = VECTOR.get("expectedSignature").asText();

  private static JsonNode vector() {
    try {
      return new ObjectMapper()
          .readTree(
              Fixtures.testdata().resolve("bankart").resolve("signing-vectors.json").toFile());
    } catch (java.io.IOException e) {
      throw new IllegalStateException("Could not read the signing vector", e);
    }
  }

  private final HmacSigner signer = new HmacSigner(SHARED_SECRET);

  @Test
  @DisplayName("reproduces the shared vector")
  void documentedVector() {
    String signature = signer.sign("POST", body(), CONTENT_TYPE, DATE, REQUEST_URI);

    assertThat(signature).isEqualTo(EXPECTED_SIGNATURE);
  }

  @Test
  @DisplayName("the body hash is of the compact JSON, not of the docs' pretty-printed rendering")
  void bodyIsHashedAsTransmitted() {
    String prettyPrinted =
        "{ \"merchantTransactionId\": \"2026-03-14-0004\", \"amount\": \"9.99\","
            + " \"currency\": \"EUR\" }";

    assertThat(BodyDigest.SHA512.hashHex(body())).isEqualTo(BODY_SHA512);
    assertThat(BodyDigest.SHA512.hashHex(prettyPrinted.getBytes(StandardCharsets.UTF_8)))
        .isNotEqualTo(BODY_SHA512);
  }

  /**
   * The header carries the signature and nothing else.
   *
   * <p>Worth pinning because the alternative is plausible and wrong. Several gateways in this
   * family put an identifier in front of the signature — {@code Gateway <API_KEY>:<BASE64>} — and a
   * reader who has met one of those would recognise the pattern here. Bankart does not.
   *
   * <p>The OpenAPI specification cannot settle it: a case-insensitive search of the whole document
   * for "signature" returns nothing, and its only {@code securityScheme} is {@code basicAuth}. What
   * settles it is the prose API reference at {@code
   * https://gateway.bankart.si/documentation/apiv3}, whose "Signature" section publishes a complete
   * worked example and shows the header as a bare Base64 value. The API key appears in the signed
   * URI and in no other part of this mechanism.
   */
  @Test
  @DisplayName(
      "X-Signature is a bare Base64 signature, with no Gateway prefix and no embedded API key")
  void headerValueIsBareBase64() {
    String signature = signer.sign("POST", body(), CONTENT_TYPE, DATE, REQUEST_URI);

    assertThat(signature).isEqualTo(EXPECTED_SIGNATURE);
    assertThat(signature)
        .doesNotContain("Gateway")
        .doesNotContain(":")
        .doesNotContain("test-api-key");
    assertThat(signature).matches("^[A-Za-z0-9+/]+={0,2}$");
  }

  /**
   * The counterpart to {@link #documentedVector()}, and the one place the two disagree: the doc's
   * concatenation block prints the URI literally as {@code /api/v3/transaction/{apiKey}/debit}, and
   * its published signature does not reproduce from that string. Both are pinned so that a future
   * reader comparing this code against the doc finds the discrepancy already resolved rather than
   * rediscovering it against a live gateway's "1004 Invalid signature".
   */
  @Test
  @DisplayName("the signed URI carries the substituted API key, not the {apiKey} placeholder")
  void uriPlaceholderIsSubstituted() {
    String withPlaceholder =
        signer.sign("POST", body(), CONTENT_TYPE, DATE, "/api/v3/transaction/{apiKey}/debit");

    assertThat(withPlaceholder).isNotEqualTo(EXPECTED_SIGNATURE);
  }

  @Test
  @DisplayName("the message is five components, newline-joined, with no trailing newline")
  void messageComposition() {
    String message = signer.canonicalMessage("POST", body(), CONTENT_TYPE, DATE, REQUEST_URI);

    assertThat(message)
        .isEqualTo(String.join("\n", "POST", BODY_SHA512, CONTENT_TYPE, DATE, REQUEST_URI));
    assertThat(message).doesNotContain("\r");
    assertThat(message).doesNotEndWith("\n");
    assertThat(message.lines()).hasSize(5);
  }

  @Test
  @DisplayName("API v2's empty additional-headers line is gone")
  void noEmptyHeaderLine() {
    String withEmptyLine =
        String.join("\n", "POST", BODY_SHA512, CONTENT_TYPE, DATE, "", REQUEST_URI);

    assertThat(signer.canonicalMessage("POST", body(), CONTENT_TYPE, DATE, REQUEST_URI))
        .isNotEqualTo(withEmptyLine);
  }

  @Test
  void signsFromASignedRequest() {
    SignedRequest request = SignedRequest.post(BODY, CONTENT_TYPE, DATE, REQUEST_URI);

    assertThat(signer.sign(request)).isEqualTo(EXPECTED_SIGNATURE);
  }

  @Test
  void verifiesItsOwnSignature() {
    SignedRequest request = SignedRequest.post(BODY, CONTENT_TYPE, DATE, REQUEST_URI);

    assertThat(signer.verify(request, EXPECTED_SIGNATURE)).isTrue();
    assertThat(signer.verify(request, "not-the-signature")).isFalse();
    assertThat(signer.verify(request, null)).isFalse();
  }

  @Test
  @DisplayName("a single changed byte anywhere changes the signature")
  void everyComponentIsCovered() {
    assertThat(signer.sign("GET", body(), CONTENT_TYPE, DATE, REQUEST_URI))
        .isNotEqualTo(EXPECTED_SIGNATURE);
    assertThat(
            signer.sign(
                "POST", "{}".getBytes(StandardCharsets.UTF_8), CONTENT_TYPE, DATE, REQUEST_URI))
        .isNotEqualTo(EXPECTED_SIGNATURE);
    assertThat(signer.sign("POST", body(), "application/json", DATE, REQUEST_URI))
        .isNotEqualTo(EXPECTED_SIGNATURE);
    assertThat(
            signer.sign("POST", body(), CONTENT_TYPE, "Tue, 14 Jul 2026 13:15:04 UTC", REQUEST_URI))
        .isNotEqualTo(EXPECTED_SIGNATURE);
    assertThat(
            signer.sign(
                "POST", body(), CONTENT_TYPE, DATE, "/api/v3/transaction/test-api-key/refund"))
        .isNotEqualTo(EXPECTED_SIGNATURE);
  }

  @Test
  void differentSecretsProduceDifferentSignatures() {
    String other =
        new HmacSigner("another-secret").sign("POST", body(), CONTENT_TYPE, DATE, REQUEST_URI);

    assertThat(other).isNotEqualTo(EXPECTED_SIGNATURE);
  }

  @Test
  @DisplayName("the signature is Base64 of the raw MAC, not of its hex")
  void base64OfBinaryMac() {
    byte[] decoded = java.util.Base64.getDecoder().decode(EXPECTED_SIGNATURE);

    assertThat(decoded).hasSize(64);
  }

  @Test
  void formatsDatesAsImfFixdate() {
    Instant instant = Instant.parse("2026-07-14T13:15:03Z");

    assertThat(HmacSigner.formatDate(instant)).isEqualTo("Tue, 14 Jul 2026 13:15:03 GMT");
  }

  @Test
  @SuppressWarnings("deprecation")
  void md5BodyDigestIsAvailableForLegacyDeployments() {
    HmacSigner legacy = new HmacSigner(SHARED_SECRET, BodyDigest.MD5);

    assertThat(legacy.canonicalMessage("POST", body(), CONTENT_TYPE, DATE, REQUEST_URI))
        .contains(BodyDigest.MD5.hashHex(body()))
        .doesNotContain(BODY_SHA512);
  }

  @Test
  void rejectsAnAbsentOrEmptySecret() {
    assertThatNullPointerException().isThrownBy(() -> new HmacSigner(null));
    assertThatIllegalArgumentException().isThrownBy(() -> new HmacSigner(""));
  }

  @Test
  void rejectsMissingComponents() {
    assertThatNullPointerException()
        .isThrownBy(() -> signer.canonicalMessage(null, body(), CONTENT_TYPE, DATE, REQUEST_URI));
    assertThatNullPointerException()
        .isThrownBy(() -> signer.canonicalMessage("POST", null, CONTENT_TYPE, DATE, REQUEST_URI));
    assertThatNullPointerException()
        .isThrownBy(() -> signer.canonicalMessage("POST", body(), null, DATE, REQUEST_URI));
    assertThatNullPointerException()
        .isThrownBy(() -> signer.canonicalMessage("POST", body(), CONTENT_TYPE, null, REQUEST_URI));
    assertThatNullPointerException()
        .isThrownBy(() -> signer.canonicalMessage("POST", body(), CONTENT_TYPE, DATE, null));
  }

  @Test
  @DisplayName("SignedRequest copies the body so a later mutation cannot change what was signed")
  void signedRequestDefensivelyCopies() {
    byte[] mutable = BODY.getBytes(StandardCharsets.UTF_8);
    SignedRequest request = new SignedRequest("POST", mutable, CONTENT_TYPE, DATE, REQUEST_URI);

    mutable[0] = 'X';

    assertThat(signer.sign(request)).isEqualTo(EXPECTED_SIGNATURE);
    assertThat(request.body()).isNotSameAs(request.body());
  }

  private static byte[] body() {
    return BODY.getBytes(StandardCharsets.UTF_8);
  }
}
