package net.simonovski.payments.bankart.internal;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatExceptionOfType;
import static org.assertj.core.api.Assertions.assertThatIllegalArgumentException;
import static org.assertj.core.api.Assertions.assertThatNullPointerException;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.stream.Stream;
import net.simonovski.payments.bankart.internal.Json.ShapeException;
import net.simonovski.payments.bankart.internal.Json.SyntaxException;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;

/**
 * The reader refuses what it cannot read, names where, and the writer's bytes are checked against
 * Jackson (test scope only) or an exact string written by hand — never against the reader it ships
 * with.
 */
class JsonTest {

  private static final ObjectMapper JACKSON = new ObjectMapper();

  private static JsonNode tree(final String json) {
    try {
      return JACKSON.readTree(json);
    } catch (Exception e) {
      throw new AssertionError("the writer produced something Jackson cannot read: " + json, e);
    }
  }

  private static Map<String, Object> obj(final String json) {
    return Json.parseObject(json);
  }

  @Nested
  class Parsing {

    static Stream<Arguments> malformed() {
      return Stream.of(
          Arguments.of("", 0, "unexpected end of input"),
          Arguments.of("   ", 3, "unexpected end of input"),
          Arguments.of("{\"a\":1} x", 8, "trailing content"),
          Arguments.of("1 2", 2, "trailing content"),
          Arguments.of("truex", 4, "trailing content"),
          Arguments.of("{}{}", 2, "trailing content"),

          // numbers
          Arguments.of("01", 1, "leading zero"),
          Arguments.of("-01", 2, "leading zero"),
          Arguments.of("00", 1, "leading zero"),
          Arguments.of("-", 1, "expected a number"),
          Arguments.of("-x", 1, "expected a number"),
          Arguments.of("+1", 0, "expected a number"),
          Arguments.of(".5", 0, "expected a number"),
          Arguments.of("1.", 2, "digit after the decimal point"),
          Arguments.of("1.e5", 2, "digit after the decimal point"),
          Arguments.of("1e", 2, "digit in the exponent"),
          Arguments.of("1e+", 3, "digit in the exponent"),
          Arguments.of("1E-", 3, "digit in the exponent"),
          Arguments.of("NaN", 0, "expected a number"),

          // strings
          Arguments.of("\"abc", 4, "unterminated string"),
          Arguments.of("\"", 1, "unterminated string"),
          Arguments.of("\"a\\", 3, "unterminated escape"),
          Arguments.of("\"\\x\"", 2, "invalid escape \\x"),
          Arguments.of("\"\\U0041\"", 2, "invalid escape \\U"),
          Arguments.of("\"\\u12\"", 3, "truncated \\u escape"),
          Arguments.of("\"\\u", 3, "truncated \\u escape"),
          Arguments.of("\"\\u12G4\"", 5, "invalid hex digit"),
          Arguments.of("\"\\uZZZZ\"", 3, "invalid hex digit"),
          Arguments.of("\"a\nb\"", 2, "unescaped control character U+000A"),
          Arguments.of("\"a\tb\"", 2, "unescaped control character U+0009"),
          Arguments.of("\"\u0000\"", 1, "unescaped control character U+0000"),
          Arguments.of("\"\u001f\"", 1, "unescaped control character U+001F"),

          // objects
          Arguments.of("{", 1, "expected a quoted object key"),
          Arguments.of("{\"a\"", 4, "expected ':'"),
          Arguments.of("{\"a\" 1}", 5, "expected ':'"),
          Arguments.of("{\"a\":", 5, "unexpected end of input"),
          Arguments.of("{\"a\":1", 6, "unterminated object"),
          Arguments.of("{\"a\":1 \"b\":2}", 7, "expected ',' or '}'"),
          Arguments.of("{\"a\":1;}", 6, "expected ',' or '}'"),
          Arguments.of("{\"a\":1,}", 7, "expected a quoted object key"),
          Arguments.of("{1:2}", 1, "expected a quoted object key"),
          Arguments.of("{'a':1}", 1, "expected a quoted object key"),
          Arguments.of("{a:1}", 1, "expected a quoted object key"),

          // arrays
          Arguments.of("[", 1, "unexpected end of input"),
          Arguments.of("[1", 2, "unterminated array"),
          Arguments.of("[1 2]", 3, "expected ',' or ']'"),
          Arguments.of("[1,]", 3, "expected a number"),
          Arguments.of("[,1]", 1, "expected a number"),

          // literals
          Arguments.of("tru", 0, "expected true"),
          Arguments.of("True", 0, "expected a number"),
          Arguments.of("fals", 0, "expected false"),
          Arguments.of("falsy", 0, "expected false"),
          Arguments.of("nul", 0, "expected null"),
          Arguments.of("nil", 0, "expected null"),
          Arguments.of("[tru]", 1, "expected true"),

          // whitespace is JSON's four characters and nothing else
          Arguments.of("\f1", 0, "expected a number"),
          Arguments.of("\u00a0{}", 0, "expected a number"));
    }

    @ParameterizedTest(name = "[{index}] {0} is refused at offset {1}")
    @MethodSource("malformed")
    @DisplayName("malformed input is refused, naming the offset and the reason")
    void refusesMalformedInput(final String text, final int offset, final String reason) {
      assertThatExceptionOfType(SyntaxException.class)
          .isThrownBy(() -> Json.parse(text))
          .withMessageContaining(reason)
          .withMessageEndingWith("at offset " + offset)
          .satisfies(e -> assertThat(e.offset()).isEqualTo(offset));
    }

    @Test
    void refusesNull() {
      assertThatNullPointerException()
          .isThrownBy(() -> Json.parse(null))
          .withMessageContaining("text");
    }

    @Test
    @DisplayName("a lone surrogate is passed through rather than refused")
    void aLoneSurrogateIsKept() {
      assertThat(Json.parse("\"\\ud83d\"")).isEqualTo("\ud83d");
    }

    @Test
    void readsEveryScalarType() {
      assertThat(Json.parse("true")).isEqualTo(Boolean.TRUE);
      assertThat(Json.parse("false")).isEqualTo(Boolean.FALSE);
      assertThat(Json.parse("null")).isNull();
      assertThat(Json.parse("\"text\"")).isEqualTo("text");
      assertThat(Json.parse("0")).isEqualTo(BigDecimal.ZERO);
      assertThat(Json.parse("-0.5")).isEqualTo(new BigDecimal("-0.5"));
      assertThat(Json.parse("12.50")).isEqualTo(new BigDecimal("12.50"));
      assertThat(Json.parse("1E+3")).isEqualTo(new BigDecimal("1E+3"));
      assertThat(Json.parse("2e-2")).isEqualTo(new BigDecimal("2e-2"));
      assertThat(Json.parse("12345678901234567890.123456789"))
          .isEqualTo(new BigDecimal("12345678901234567890.123456789"));
    }

    @Test
    @DisplayName("a number keeps the scale it arrived with")
    void aNumberKeepsItsScale() {
      assertThat(((BigDecimal) Json.parse("10.00")).toPlainString()).isEqualTo("10.00");
    }

    @Test
    void readsEscapes() {
      assertThat(Json.parse("\"\\\" \\\\ \\/ \\b \\f \\n \\r \\t\""))
          .isEqualTo("\" \\ / \b \f \n \r \t");
      assertThat(Json.parse("\"\\u0041\\u00e9\\u00E9\"")).isEqualTo("A\u00e9\u00e9");
    }

    @Test
    @DisplayName("a surrogate pair written as two \\u escapes reassembles into one code point")
    void surrogatePairs() {
      final Object value = Json.parse("\"\\ud83d\\ude00\"");

      assertThat(value).isEqualTo("\uD83D\uDE00");
      assertThat(((String) value).codePointAt(0)).isEqualTo(0x1F600);
    }

    @Test
    void keepsRawNonAsciiText() {
      assertThat(Json.parse("\"\u00e9\uD83D\uDE00\"")).isEqualTo("\u00e9\uD83D\uDE00");
    }

    @Test
    void allowsTheFourJsonWhitespaceCharactersEverywhere() {
      final Map<String, Object> parsed =
          Json.parseObject(" \t\r\n{ \"a\" \n:\t[ 1 ,\r2 ] ,\n\"b\" : { } } \n ");

      assertThat(parsed).containsOnlyKeys("a", "b");
      assertThat(parsed.get("a")).isEqualTo(List.of(BigDecimal.ONE, new BigDecimal("2")));
      assertThat(parsed.get("b")).isEqualTo(Map.of());
    }

    @Test
    void readsEmptyContainers() {
      assertThat(Json.parse("{}")).isEqualTo(Map.of());
      assertThat(Json.parse("[]")).isEqualTo(List.of());
      assertThat(Json.parse("[[],{}]")).isEqualTo(List.of(List.of(), Map.of()));
    }

    @Test
    void readsLiteralsInsideContainers() {
      assertThat(Json.parse("[true,false,null]"))
          .isEqualTo(java.util.Arrays.asList(true, false, null));
    }

    @Test
    void keepsDocumentOrderAndLetsTheLastDuplicateWin() {
      final Map<String, Object> parsed = Json.parseObject("{\"z\":1,\"a\":2,\"z\":3}");

      assertThat(parsed.keySet()).containsExactly("z", "a");
      assertThat(parsed.get("z")).isEqualTo(new BigDecimal("3"));
    }

    @Test
    void aKeyMayContainEscapesAndAnyCharacter() {
      assertThat(Json.parseObject("{\"3dsecure\":1,\"a\\nb\":2,\"\":3}"))
          .containsOnlyKeys("3dsecure", "a\nb", "");
    }

    @Test
    void parseObjectReturnsTheObject() {
      assertThat(Json.parseObject("{\"a\":\"b\"}")).isEqualTo(Map.of("a", "b"));
    }

    @ParameterizedTest(name = "[{index}] {0}")
    @MethodSource("topLevelNonObjects")
    @DisplayName("parseObject refuses a top level that is not an object, at offset zero")
    void parseObjectRefusesOtherTopLevels(final String text) {
      assertThatExceptionOfType(SyntaxException.class)
          .isThrownBy(() -> Json.parseObject(text))
          .withMessageContaining("expected a JSON object")
          .satisfies(e -> assertThat(e.offset()).isZero());
    }

    static Stream<String> topLevelNonObjects() {
      return Stream.of("[]", "[{}]", "\"x\"", "1", "true", "null");
    }

    @Test
    void parseObjectStillReportsMalformedDocumentsAsSuch() {
      assertThatExceptionOfType(SyntaxException.class)
          .isThrownBy(() -> Json.parseObject("{\"a\":"))
          .satisfies(e -> assertThat(e.offset()).isEqualTo(5));
    }
  }

  @Nested
  class Depth {

    private static String arrays(final int depth) {
      return "[".repeat(depth) + "]".repeat(depth);
    }

    private static String objects(final int depth) {
      return "{\"a\":".repeat(depth) + "1" + "}".repeat(depth);
    }

    @Test
    void maxDepthIsSixtyFour() {
      assertThat(Json.MAX_DEPTH).isEqualTo(64);
    }

    @Test
    @DisplayName("exactly MAX_DEPTH levels of arrays are accepted")
    void acceptsArraysAtTheLimit() {
      assertThat(Json.parse(arrays(Json.MAX_DEPTH))).isInstanceOf(List.class);
    }

    @Test
    void acceptsObjectsAtTheLimit() {
      assertThat(Json.parseObject(objects(Json.MAX_DEPTH))).containsKey("a");
    }

    @Test
    @DisplayName("one level past MAX_DEPTH is refused at the bracket that exceeds it")
    void refusesArraysPastTheLimit() {
      assertThatExceptionOfType(SyntaxException.class)
          .isThrownBy(() -> Json.parse(arrays(Json.MAX_DEPTH + 1)))
          .withMessageContaining("nesting deeper than 64 levels")
          .satisfies(e -> assertThat(e.offset()).isEqualTo(Json.MAX_DEPTH));
    }

    @Test
    void refusesObjectsPastTheLimit() {
      assertThatExceptionOfType(SyntaxException.class)
          .isThrownBy(() -> Json.parseObject(objects(Json.MAX_DEPTH + 1)))
          .withMessageContaining("nesting deeper than 64 levels");
    }

    @Test
    @DisplayName("a hostile depth fails cleanly instead of overflowing the stack")
    void refusesAbsurdDepth() {
      assertThatExceptionOfType(SyntaxException.class)
          .isThrownBy(() -> Json.parse("[".repeat(200_000)));
    }

    @Test
    @DisplayName("depth is released when a container closes, so siblings do not accumulate")
    void siblingsDoNotAccumulateDepth() {
      final String siblings = "[" + "[],".repeat(500) + "{}]";

      assertThat((List<?>) Json.parse(siblings)).hasSize(501);
    }

    @Test
    void depthIsReleasedAfterAnEmptyContainerToo() {
      final String text = "[" + "[[[[[[[[[[]]]]]]]]]],".repeat(20) + "[]]";

      assertThat((List<?>) Json.parse(text)).hasSize(21);
    }
  }

  @Nested
  class Writing {

    @Test
    @DisplayName("write omits null values and keeps the map's order")
    void omitsNulls() {
      final Map<String, Object> fields = new LinkedHashMap<>();
      fields.put("b", "x");
      fields.put("skipped", null);
      fields.put("a", 1);
      fields.put("alsoSkipped", null);
      fields.put("c", true);

      assertThat(Json.write(fields)).isEqualTo("{\"b\":\"x\",\"a\":1,\"c\":true}");
    }

    @Test
    void writesEmptyAndAllNullMapsAsEmptyObjects() {
      final Map<String, Object> nulls = new LinkedHashMap<>();
      nulls.put("a", null);

      assertThat(Json.write(Map.of())).isEqualTo("{}");
      assertThat(Json.write(nulls)).isEqualTo("{}");
    }

    @Test
    @DisplayName("writeValue renders a null as the literal null")
    void writeValueRendersNull() {
      assertThat(Json.writeValue(null)).isEqualTo("null");
    }

    @Test
    void writesEveryScalar() {
      assertThat(Json.writeValue("text")).isEqualTo("\"text\"");
      assertThat(Json.writeValue(true)).isEqualTo("true");
      assertThat(Json.writeValue(false)).isEqualTo("false");
      assertThat(Json.writeValue(7)).isEqualTo("7");
      assertThat(Json.writeValue(-7L)).isEqualTo("-7");
      assertThat(Json.writeValue(1.5d)).isEqualTo("1.5");
      assertThat(Json.writeValue(new java.math.BigInteger("123456789012345678901234567890")))
          .isEqualTo("123456789012345678901234567890");
    }

    @Test
    @DisplayName("a BigDecimal is written plain, never in scientific notation")
    void bigDecimalIsPlain() {
      assertThat(Json.writeValue(new BigDecimal("1E+3"))).isEqualTo("1000");
      assertThat(Json.writeValue(new BigDecimal("9.99E+2"))).isEqualTo("999");
      assertThat(Json.writeValue(new BigDecimal("1E-9"))).isEqualTo("0.000000001");
      assertThat(Json.writeValue(new BigDecimal("-1.50"))).isEqualTo("-1.50");
      assertThat(Json.writeValue(BigDecimal.ZERO)).isEqualTo("0");
    }

    @Test
    void escapesQuoteBackslashAndTheNamedControlCharacters() {
      assertThat(Json.string("\"\\\b\f\n\r\t")).isEqualTo("\"\\\"\\\\\\b\\f\\n\\r\\t\"");
    }

    @Test
    void escapesOtherControlCharactersAsLowercaseUnicodeEscapes() {
      assertThat(Json.string("\u0000\u0001\u000b\u001f"))
          .isEqualTo("\"\\u0000\\u0001\\u000b\\u001f\"");
    }

    @Test
    @DisplayName("characters from space up are written as they are")
    void leavesEverythingElseAlone() {
      assertThat(Json.string(" /\u007f\u00e9\u20ac\uD83D\uDE00"))
          .isEqualTo("\" /\u007f\u00e9\u20ac\uD83D\uDE00\"");
      assertThat(Json.string("")).isEqualTo("\"\"");
    }

    @Test
    @DisplayName("every escaped string reads back through Jackson as the original")
    void escapedStringsSurviveAnIndependentReader() {
      final StringBuilder every = new StringBuilder();
      for (char c = 0; c < 0x80; c++) {
        every.append(c);
      }
      every.append("\u00e9\u20ac\uD83D\uDE00\"\\");

      assertThat(tree(Json.string(every.toString())).asText()).isEqualTo(every.toString());
    }

    @Test
    void escapesKeysAsWellAsValues() {
      final Map<String, Object> fields = new LinkedHashMap<>();
      fields.put("a\"b\n", "c\\d");

      assertThat(Json.write(fields)).isEqualTo("{\"a\\\"b\\n\":\"c\\\\d\"}");
    }

    @Test
    void writesNestedMapsAndCollections() {
      final Map<String, Object> inner = new LinkedHashMap<>();
      inner.put("k", "v");
      inner.put("dropped", null);
      final Map<String, Object> fields = new LinkedHashMap<>();
      fields.put("list", java.util.Arrays.asList(1, "two", null, List.of(true), inner));
      fields.put("map", inner);
      fields.put("empty", List.of());
      fields.put("set", new java.util.LinkedHashSet<>(List.of("x", "y")));

      final String json = Json.write(fields);

      assertThat(json)
          .isEqualTo(
              "{\"list\":[1,\"two\",null,[true],{\"k\":\"v\"}],\"map\":{\"k\":\"v\"},"
                  + "\"empty\":[],\"set\":[\"x\",\"y\"]}");
      assertThat(tree(json))
          .isEqualTo(
              tree(
                  "{\"list\":[1,\"two\",null,[true],{\"k\":\"v\"}],\"map\":{\"k\":\"v\"},\"empty\":[],"
                      + "\"set\":[\"x\",\"y\"]}"));
    }

    @Test
    @DisplayName("a null inside a list is written as null, because position matters there")
    void nullsInListsAreKept() {
      assertThat(Json.writeValue(java.util.Arrays.asList(null, "a", null)))
          .isEqualTo("[null,\"a\",null]");
    }

    @Test
    void aWrittenDocumentIsValidJsonToAnIndependentParser() {
      final Map<String, Object> fields = new LinkedHashMap<>();
      fields.put("amount", new BigDecimal("1E+3"));
      fields.put("text", "q\"u\\o\nte\u0001");
      fields.put("n", 12);
      fields.put("nested", Map.of("x", List.of(1, 2)));

      final JsonNode node = tree(Json.write(fields));

      assertThat(node.get("amount").decimalValue()).isEqualByComparingTo("1000");
      assertThat(node.get("text").asText()).isEqualTo("q\"u\\o\nte\u0001");
      assertThat(node.get("n").intValue()).isEqualTo(12);
      assertThat(node.get("nested").get("x")).hasSize(2);
    }

    @Test
    void refusesATypeWithNoJsonRendering() {
      assertThatIllegalArgumentException()
          .isThrownBy(() -> Json.writeValue(new Object()))
          .withMessageContaining("no JSON rendering for java.lang.Object");
      assertThatIllegalArgumentException()
          .isThrownBy(() -> Json.writeValue(Optional.of(1)))
          .withMessageContaining("java.util.Optional");
      assertThatIllegalArgumentException()
          .isThrownBy(() -> Json.writeValue('c'))
          .withMessageContaining("java.lang.Character");
    }

    @Test
    void refusesAnUnsupportedTypeNestedInsideADocument() {
      final Map<String, Object> fields = new LinkedHashMap<>();
      fields.put("ok", 1);
      fields.put("bad", List.of(Map.of("deep", new Object())));

      assertThatIllegalArgumentException().isThrownBy(() -> Json.write(fields));
    }
  }

  @Nested
  class Accessors {

    @Test
    void stringReadsTextAndCoercesScalars() {
      final Map<String, Object> json =
          obj("{\"s\":\"x\",\"n\":12.50,\"e\":1E+3,\"t\":true,\"f\":false,\"nil\":null}");

      assertThat(Json.string(json, "s")).isEqualTo("x");
      assertThat(Json.string(json, "n")).isEqualTo("12.50");
      assertThat(Json.string(json, "e")).isEqualTo("1000");
      assertThat(Json.string(json, "t")).isEqualTo("true");
      assertThat(Json.string(json, "f")).isEqualTo("false");
      assertThat(Json.string(json, "nil")).isNull();
      assertThat(Json.string(json, "absent")).isNull();
    }

    @Test
    void aNullObjectAnswersNullEverywhere() {
      assertThat(Json.string(null, "k")).isNull();
      assertThat(Json.decimal(null, "k")).isNull();
      assertThat(Json.integer(null, "k")).isNull();
      assertThat(Json.integer(null, "k", 9)).isEqualTo(9);
      assertThat(Json.bool(null, "k")).isNull();
      assertThat(Json.flag(null, "k")).isFalse();
      assertThat(Json.object(null, "k")).isNull();
      assertThat(Json.list(null, "k", m -> m)).isNull();
      assertThat(Json.objectMap(null, "k", m -> m)).isNull();
      assertThat(Json.stringMap(null, "k")).isNull();
      assertThat(Json.rawObject(null, "k")).isNull();
    }

    @Test
    void stringRefusesAnObjectOrAnArray() {
      final Map<String, Object> json = obj("{\"o\":{},\"a\":[]}");

      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.string(json, "o"))
          .withMessage("\"o\" must be text, was an object");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.string(json, "a"))
          .withMessage("\"a\" must be text, was an array");
    }

    @Test
    @DisplayName("a value the parser never produces is still described by its class")
    void describesAForeignType() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.string(Map.of("k", 5), "k"))
          .withMessage("\"k\" must be text, was Integer");
    }

    @Test
    void decimalReadsNumbersAndNumericStrings() {
      final Map<String, Object> json =
          obj("{\"n\":12.50,\"s\":\"12.50\",\"padded\":\" 3 \",\"exp\":\"1e2\",\"nil\":null}");

      assertThat(Json.decimal(json, "n")).isEqualTo(new BigDecimal("12.50"));
      assertThat(Json.decimal(json, "s")).isEqualTo(new BigDecimal("12.50"));
      assertThat(Json.decimal(json, "padded")).isEqualTo(new BigDecimal("3"));
      assertThat(Json.decimal(json, "exp")).isEqualByComparingTo("100");
      assertThat(Json.decimal(json, "nil")).isNull();
      assertThat(Json.decimal(json, "absent")).isNull();
    }

    @Test
    void decimalRefusesNonNumericText() {
      final Map<String, Object> json = obj("{\"s\":\"abc\"}");

      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.decimal(json, "s"))
          .withMessage("\"s\" must be a number, was \"abc\"");
    }

    @Test
    @DisplayName("blank text is not a number, and is described as text")
    void decimalRefusesBlankText() {
      final Map<String, Object> json = obj("{\"s\":\"  \",\"empty\":\"\"}");

      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.decimal(json, "s"))
          .withMessage("\"s\" must be a number, was text");
      assertThatExceptionOfType(ShapeException.class).isThrownBy(() -> Json.decimal(json, "empty"));
    }

    @Test
    void decimalRefusesTheWrongShape() {
      final Map<String, Object> json = obj("{\"b\":true,\"o\":{},\"a\":[1]}");

      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.decimal(json, "b"))
          .withMessage("\"b\" must be a number, was a boolean");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.decimal(json, "o"))
          .withMessage("\"o\" must be a number, was an object");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.decimal(json, "a"))
          .withMessage("\"a\" must be a number, was an array");
    }

    @Test
    void integerReadsNumbersAndNumericStrings() {
      final Map<String, Object> json =
          obj("{\"n\":42,\"s\":\"2016\",\"whole\":42.0,\"exp\":1E+3,\"neg\":-7,\"nil\":null}");

      assertThat(Json.integer(json, "n")).isEqualTo(42);
      assertThat(Json.integer(json, "s")).isEqualTo(2016);
      assertThat(Json.integer(json, "whole")).isEqualTo(42);
      assertThat(Json.integer(json, "exp")).isEqualTo(1000);
      assertThat(Json.integer(json, "neg")).isEqualTo(-7);
      assertThat(Json.integer(json, "nil")).isNull();
      assertThat(Json.integer(json, "absent")).isNull();
    }

    @Test
    @DisplayName("a fractional or out-of-range integer is refused, not truncated")
    void integerRefusesFractionsAndOverflow() {
      final Map<String, Object> json = obj("{\"frac\":4.5,\"big\":3000000000,\"str\":\"1.5\"}");

      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.integer(json, "frac"))
          .withMessage("\"frac\" must be an integer, was 4.5");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.integer(json, "big"))
          .withMessage("\"big\" must be an integer, was 3000000000");
      assertThatExceptionOfType(ShapeException.class).isThrownBy(() -> Json.integer(json, "str"));
    }

    @Test
    void integerRefusesTheWrongShape() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.integer(obj("{\"k\":\"x\"}"), "k"))
          .withMessage("\"k\" must be a number, was \"x\"");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.integer(obj("{\"k\":[]}"), "k"));
    }

    @Test
    void integerWithAFallbackAnswersItWhereAbsentOrNull() {
      final Map<String, Object> json = obj("{\"n\":5,\"nil\":null,\"zero\":0}");

      assertThat(Json.integer(json, "n", 9)).isEqualTo(5);
      assertThat(Json.integer(json, "zero", 9)).isZero();
      assertThat(Json.integer(json, "nil", 9)).isEqualTo(9);
      assertThat(Json.integer(json, "absent", -1)).isEqualTo(-1);
    }

    @Test
    void integerWithAFallbackStillRefusesAMalformedValue() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.integer(obj("{\"k\":1.5}"), "k", 0));
    }

    @Test
    void boolReadsBooleansAndTheStringsTrueAndFalse() {
      final Map<String, Object> json =
          obj(
              "{\"t\":true,\"f\":false,\"st\":\"true\",\"sf\":\"false\",\"ST\":\"TRUE\",\"Sf\":\"False\","
                  + "\"nil\":null}");

      assertThat(Json.bool(json, "t")).isTrue();
      assertThat(Json.bool(json, "f")).isFalse();
      assertThat(Json.bool(json, "st")).isTrue();
      assertThat(Json.bool(json, "sf")).isFalse();
      assertThat(Json.bool(json, "ST")).isTrue();
      assertThat(Json.bool(json, "Sf")).isFalse();
      assertThat(Json.bool(json, "nil")).isNull();
      assertThat(Json.bool(json, "absent")).isNull();
    }

    @Test
    void boolRefusesAnythingElse() {
      final Map<String, Object> json = obj("{\"yes\":\"yes\",\"one\":1,\"o\":{},\"empty\":\"\"}");

      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.bool(json, "yes"))
          .withMessage("\"yes\" must be a boolean, was text");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.bool(json, "one"))
          .withMessage("\"one\" must be a boolean, was a number");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.bool(json, "o"))
          .withMessage("\"o\" must be a boolean, was an object");
      assertThatExceptionOfType(ShapeException.class).isThrownBy(() -> Json.bool(json, "empty"));
    }

    @Test
    void flagDefaultsToFalse() {
      final Map<String, Object> json = obj("{\"t\":true,\"f\":false,\"st\":\"true\",\"nil\":null}");

      assertThat(Json.flag(json, "t")).isTrue();
      assertThat(Json.flag(json, "st")).isTrue();
      assertThat(Json.flag(json, "f")).isFalse();
      assertThat(Json.flag(json, "nil")).isFalse();
      assertThat(Json.flag(json, "absent")).isFalse();
    }

    @Test
    void flagStillRefusesAMalformedValue() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.flag(obj("{\"success\":\"maybe\"}"), "success"));
    }

    @Test
    void enumValueGoesThroughFromWire() {
      final Map<String, Object> json = obj("{\"k\":\"hello\",\"n\":5}");

      final String upper = Json.enumValue(json, "k", String::toUpperCase);
      assertThat(upper).isEqualTo("HELLO");
      final String coerced = Json.enumValue(json, "n", s -> "got " + s);
      assertThat(coerced).isEqualTo("got 5");
    }

    @Test
    @DisplayName("fromWire is not consulted for an absent or null field")
    void enumValueSkipsFromWireWhenAbsent() {
      final AtomicInteger calls = new AtomicInteger();
      final Map<String, Object> json = obj("{\"nil\":null}");

      final Integer nil = Json.enumValue(json, "nil", s -> calls.incrementAndGet());
      assertThat(nil).isNull();
      final Integer absent = Json.enumValue(json, "absent", s -> calls.incrementAndGet());
      assertThat(absent).isNull();
      assertThat(calls).hasValue(0);
    }

    @Test
    void enumValueRefusesAnObject() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.enumValue(obj("{\"k\":{}}"), "k", s -> s));
    }

    @Test
    void objectReadsANestedObject() {
      final Map<String, Object> json = obj("{\"o\":{\"a\":1},\"nil\":null}");

      assertThat(Json.object(json, "o")).containsOnlyKeys("a");
      assertThat(Json.object(json, "nil")).isNull();
      assertThat(Json.object(json, "absent")).isNull();
    }

    @Test
    void objectRefusesAnythingButAnObject() {
      final Map<String, Object> json = obj("{\"s\":\"x\",\"a\":[],\"n\":1}");

      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.object(json, "s"))
          .withMessage("\"s\" must be an object, was text");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.object(json, "a"))
          .withMessage("\"a\" must be an object, was an array");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.object(json, "n"))
          .withMessage("\"n\" must be an object, was a number");
    }

    @Test
    void objectWithAReaderAppliesItOnlyToAPresentObject() {
      final AtomicInteger calls = new AtomicInteger();
      final Map<String, Object> json = obj("{\"o\":{\"a\":\"x\"},\"nil\":null}");

      final String read =
          Json.object(
              json,
              "o",
              nested -> {
                calls.incrementAndGet();
                return Json.string(nested, "a");
              });
      assertThat(read).isEqualTo("x");
      final Integer nil = Json.object(json, "nil", nested -> calls.incrementAndGet());
      assertThat(nil).isNull();
      final Integer absent = Json.object(json, "absent", nested -> calls.incrementAndGet());
      assertThat(absent).isNull();
      assertThat(calls).hasValue(1);
    }

    @Test
    void listReadsEachElementThroughTheReader() {
      final Map<String, Object> json = obj("{\"l\":[{\"a\":\"1\"},{\"a\":\"2\"}],\"empty\":[]}");

      assertThat(Json.list(json, "l", m -> Json.string(m, "a"))).containsExactly("1", "2");
      assertThat(Json.list(json, "empty", m -> m)).isNotNull().isEmpty();
    }

    @Test
    void listIsNullWhereAbsentOrNull() {
      final Map<String, Object> json = obj("{\"nil\":null}");

      assertThat(Json.list(json, "nil", m -> m)).isNull();
      assertThat(Json.list(json, "absent", m -> m)).isNull();
    }

    @Test
    void listRefusesANonArray() {
      final Map<String, Object> json = obj("{\"s\":\"x\",\"o\":{}}");

      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.list(json, "s", m -> m))
          .withMessage("\"s\" must be an array, was text");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.list(json, "o", m -> m))
          .withMessage("\"o\" must be an array, was an object");
    }

    @Test
    void listRefusesAnElementThatIsNotAnObject() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.list(obj("{\"l\":[{},\"x\"]}"), "l", m -> m))
          .withMessage("\"l[]\" must be an object, was text");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.list(obj("{\"l\":[[]]}"), "l", m -> m))
          .withMessage("\"l[]\" must be an object, was an array");
    }

    @Test
    void listRefusesANullElementAsAShapeError() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.list(obj("{\"l\":[null]}"), "l", m -> m));
    }

    @Test
    void objectMapReadsEachValueInDocumentOrder() {
      final Map<String, Object> json = obj("{\"m\":{\"z\":{\"a\":\"1\"},\"b\":{\"a\":\"2\"}}}");

      final Map<String, String> read = Json.objectMap(json, "m", v -> Json.string(v, "a"));

      assertThat(read).containsExactly(Map.entry("z", "1"), Map.entry("b", "2"));
    }

    @Test
    void objectMapIsNullWhereAbsentAndEmptyWhereEmpty() {
      final Map<String, Object> json = obj("{\"nil\":null,\"m\":{}}");

      assertThat(Json.objectMap(json, "nil", v -> v)).isNull();
      assertThat(Json.objectMap(json, "absent", v -> v)).isNull();
      assertThat(Json.objectMap(json, "m", v -> v)).isNotNull().isEmpty();
    }

    @Test
    void objectMapRefusesAValueThatIsNotAnObject() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.objectMap(obj("{\"m\":{\"k\":\"x\"}}"), "m", v -> v))
          .withMessage("\"m.k\" must be an object, was text");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.objectMap(obj("{\"m\":{\"k\":[]}}"), "m", v -> v))
          .withMessage("\"m.k\" must be an object, was an array");
    }

    @Test
    void objectMapRefusesANonObjectContainer() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.objectMap(obj("{\"m\":[]}"), "m", v -> v))
          .withMessage("\"m\" must be an object, was an array");
    }

    @Test
    void objectMapRefusesANullValueAsAShapeError() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.objectMap(obj("{\"m\":{\"k\":null}}"), "m", v -> v));
    }

    @Test
    void stringMapRendersScalarsAsTextInDocumentOrder() {
      final Map<String, Object> json =
          obj("{\"m\":{\"z\":\"s\",\"n\":1.50,\"t\":true,\"nil\":null}}");

      final Map<String, String> read = Json.stringMap(json, "m");

      assertThat(read)
          .containsExactly(
              Map.entry("z", "s"),
              Map.entry("n", "1.50"),
              Map.entry("t", "true"),
              new java.util.AbstractMap.SimpleEntry<>("nil", null));
    }

    @Test
    void stringMapIsNullWhereAbsent() {
      assertThat(Json.stringMap(obj("{\"nil\":null}"), "nil")).isNull();
      assertThat(Json.stringMap(obj("{}"), "m")).isNull();
    }

    @Test
    void stringMapRefusesANestedValueOrContainer() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.stringMap(obj("{\"m\":{\"k\":{}}}"), "m"))
          .withMessage("\"k\" must be text, was an object");
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.stringMap(obj("{\"m\":\"x\"}"), "m"));
    }

    @Test
    void rawObjectPassesTheParsedValuesThrough() {
      final Map<String, Object> json =
          obj("{\"x\":{\"s\":\"a\",\"n\":1,\"b\":false,\"l\":[1],\"o\":{\"i\":2}}}");

      final Map<String, Object> raw = Json.rawObject(json, "x");

      assertThat(raw)
          .containsEntry("s", "a")
          .containsEntry("n", BigDecimal.ONE)
          .containsEntry("b", false)
          .containsEntry("l", List.of(BigDecimal.ONE));
      assertThat(raw.get("o")).isEqualTo(Map.of("i", new BigDecimal("2")));
      assertThat(Json.rawObject(json, "absent")).isNull();
    }

    @Test
    void rawObjectRefusesANonObject() {
      assertThatExceptionOfType(ShapeException.class)
          .isThrownBy(() -> Json.rawObject(obj("{\"x\":[]}"), "x"));
    }

    @Test
    void amountIsAlwaysAPlainDecimalString() {
      assertThat(Json.amount(null)).isNull();
      assertThat(Json.amount(new BigDecimal("12.50"))).isEqualTo("12.50");
      assertThat(Json.amount(new BigDecimal("1E+2"))).isEqualTo("100");
      assertThat(Json.amount(BigDecimal.ZERO)).isEqualTo("0");
    }

    @Test
    void exceptionsCarryTheirMessages() {
      final SyntaxException syntax = new SyntaxException("boom", 7);
      final ShapeException shape = new ShapeException("odd");

      assertThat(syntax).hasMessage("boom").isInstanceOf(RuntimeException.class);
      assertThat(syntax.offset()).isEqualTo(7);
      assertThat(shape).hasMessage("odd").isInstanceOf(RuntimeException.class);
    }

    @Test
    @DisplayName("the accessors never mutate the document they read")
    void accessorsDoNotMutate() {
      final Map<String, Object> json = obj("{\"a\":{\"b\":1},\"l\":[{}]}");
      final Set<String> before = new HashSet<>(json.keySet());
      final List<Object> list = new ArrayList<>((List<?>) json.get("l"));

      Json.object(json, "a");
      Json.list(json, "l", m -> m);

      assertThat(json.keySet()).isEqualTo(before);
      assertThat((List<?>) json.get("l")).isEqualTo(list);
    }
  }
}
