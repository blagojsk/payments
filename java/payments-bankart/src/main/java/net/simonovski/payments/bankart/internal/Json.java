package net.simonovski.payments.bankart.internal;

import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.function.Function;

/**
 * NOT API. The JSON reader and writer every request body, response and callback goes through.
 *
 * <p>It exists so this module ships with ZERO runtime dependencies. A consumer on Jackson 3 cannot
 * have a transitive Jackson 2 mediated away: {@code com.fasterxml.jackson.core:jackson-databind}
 * and {@code tools.jackson.core:jackson-databind} are different coordinates with different package
 * names, so both land on the classpath. Bankart's documents are large and polymorphic, but every
 * shape this library reads or writes is fixed by its own model classes, so a general JSON library's
 * reach is not needed — {@link Codec} holds the mapping.
 *
 * <p>The PARSER is strict on purpose. A callback endpoint is public and unauthenticated until the
 * signature is checked, so this refuses malformed input rather than repairing it, caps nesting
 * depth so a hostile body cannot exhaust the stack through the recursive descent, and names the
 * offset in every message.
 *
 * <p>The ACCESSORS keep the leniency the gateway's own documents need, and no more. An absent key
 * or a JSON {@code null} is the normal case and answers null. A scalar of the wrong JSON type is
 * coerced, because the docs' examples disagree with their own field tables: an amount sent as a
 * string in one example and a number in another, a code typed as a number and sent as {@code
 * "2016"}, a boolean sent as {@code "false"}. A value of the wrong SHAPE — an object where text
 * belongs, a string where a list belongs — is a {@link ShapeException}, because a response that
 * cannot be read must surface as an error rather than as a silent null.
 */
public final class Json {

  /**
   * How deep a document may nest before it is refused.
   *
   * <p>Sixty-four is far beyond anything this gateway sends — a status response nests four or five
   * — and far below what recursive descent needs to overflow a default stack.
   */
  public static final int MAX_DEPTH = 64;

  private Json() {}

  /**
   * One JSON object from {@code fields}, in iteration order.
   *
   * <p>A null VALUE is omitted rather than written as {@code null}: every request body is a sparse
   * set of optional parameters, the gateway's schemas declare {@code additionalProperties: false}
   * with no nullable fields, and this is what the library sent when Jackson wrote it with {@code
   * NON_NULL}. Pass a {@link java.util.LinkedHashMap} to control the order — the tests assert the
   * exact bytes.
   */
  public static String write(final Map<String, Object> fields) {
    final StringBuilder out = new StringBuilder();
    appendObject(out, fields);
    return out.toString();
  }

  /**
   * One JSON value: a string, a number, a boolean, {@code null}, a map, or a collection.
   *
   * <p>Unlike {@link #write(Map)} this renders a null as the literal {@code null} — it is a value
   * in its own right here rather than an omitted parameter.
   *
   * @throws IllegalArgumentException for a type with no JSON rendering, which is a bug in the
   *     caller
   */
  public static String writeValue(final Object value) {
    final StringBuilder out = new StringBuilder();
    appendValue(out, value);
    return out.toString();
  }

  /** The quoted, escaped literal for {@code value} — {@code "like this"}, with the quotes. */
  public static String string(final String value) {
    final StringBuilder out = new StringBuilder();
    appendString(out, value);
    return out.toString();
  }

  /**
   * One JSON document as {@link Map}, {@link List}, {@link String}, {@link BigDecimal}, {@link
   * Boolean} or null.
   *
   * <p>Anything after the top-level value is refused: a body that parses as a number followed by
   * rubbish is not a body this adapter should act on half of.
   *
   * @throws SyntaxException naming the offset, for anything malformed
   */
  public static Object parse(final String text) {
    Objects.requireNonNull(text, "text must not be null");
    final Parser parser = new Parser(text);
    final Object value = parser.readValue();
    parser.skipWhitespace();
    if (!parser.atEnd()) {
      throw parser.error("unexpected trailing content after the top-level value");
    }
    return value;
  }

  /**
   * The same, insisting the top-level value is an object — which every Bankart response and
   * callback is.
   *
   * @throws SyntaxException if the document is malformed or is not an object
   */
  public static Map<String, Object> parseObject(final String text) {
    final Object value = parse(text);
    if (!(value instanceof Map)) {
      throw new SyntaxException("expected a JSON object at the top level at offset 0", 0);
    }
    return asObject(value);
  }

  /**
   * One text field. A number or boolean is rendered as text; an object or array is a shape error.
   */
  public static String string(final Map<String, Object> object, final String key) {
    final Object value = get(object, key);
    return switch (value) {
      case null -> null;
      case String s -> s;
      case BigDecimal decimal -> decimal.toPlainString();
      case Boolean flag -> flag.toString();
      default -> throw shape(key, "text", value);
    };
  }

  /**
   * One decimal field, from a JSON number or a numeric string — the docs send amounts both ways.
   */
  public static BigDecimal decimal(final Map<String, Object> object, final String key) {
    final Object value = get(object, key);
    return switch (value) {
      case null -> null;
      case BigDecimal decimal -> decimal;
      case String s when !s.isBlank() -> parseDecimal(key, s);
      default -> throw shape(key, "a number", value);
    };
  }

  /**
   * One integer field, from a JSON number or a numeric string — a callback's {@code code} is typed
   * as a number and the docs' example sends {@code "2016"}. A fractional or out-of-range value is a
   * shape error rather than a truncation.
   */
  public static Integer integer(final Map<String, Object> object, final String key) {
    final BigDecimal value = decimal(object, key);
    if (value == null) {
      return null;
    }
    try {
      return value.intValueExact();
    } catch (ArithmeticException e) {
      throw new ShapeException("\"" + key + "\" must be an integer, was " + value.toPlainString());
    }
  }

  /**
   * The same, answering {@code fallback} where absent — for a primitive field such as {@code
   * errorCode}.
   */
  public static int integer(
      final Map<String, Object> object, final String key, final int fallback) {
    final Integer value = integer(object, key);
    return value == null ? fallback : value;
  }

  /** One boolean field, from a JSON boolean or the strings {@code "true"} / {@code "false"}. */
  public static Boolean bool(final Map<String, Object> object, final String key) {
    final Object value = get(object, key);
    return switch (value) {
      case null -> null;
      case Boolean flag -> flag;
      case String s when s.equalsIgnoreCase("true") -> Boolean.TRUE;
      case String s when s.equalsIgnoreCase("false") -> Boolean.FALSE;
      default -> throw shape(key, "a boolean", value);
    };
  }

  /**
   * The same, answering {@code false} where absent — for a primitive field such as {@code success}.
   */
  public static boolean flag(final Map<String, Object> object, final String key) {
    final Boolean value = bool(object, key);
    return value != null && value;
  }

  /** One enum field, read from its text through {@code fromWire}. Null where absent. */
  public static <E> E enumValue(
      final Map<String, Object> object, final String key, final Function<String, E> fromWire) {
    final String value = string(object, key);
    return value == null ? null : fromWire.apply(value);
  }

  /** One nested object, or null. */
  public static Map<String, Object> object(final Map<String, Object> object, final String key) {
    final Object value = get(object, key);
    return switch (value) {
      case null -> null;
      case Map<?, ?> map -> asObject(map);
      default -> throw shape(key, "an object", value);
    };
  }

  /** One nested object read through {@code reader}, or null. */
  public static <T> T object(
      final Map<String, Object> object,
      final String key,
      final Function<Map<String, Object>, T> reader) {
    final Map<String, Object> nested = object(object, key);
    return nested == null ? null : reader.apply(nested);
  }

  /**
   * An array of objects, each read through {@code reader}. Null where absent; an element that is
   * not an object is a shape error.
   */
  public static <T> List<T> list(
      final Map<String, Object> object,
      final String key,
      final Function<Map<String, Object>, T> reader) {
    final Object value = get(object, key);
    if (value == null) {
      return null;
    }
    if (!(value instanceof List<?> items)) {
      throw shape(key, "an array", value);
    }
    final List<T> out = new ArrayList<>(items.size());
    for (final Object item : items) {
      if (!(item instanceof Map<?, ?> map)) {
        throw shape(key + "[]", "an object", item);
      }
      out.add(reader.apply(asObject(map)));
    }
    return out;
  }

  /**
   * An object of objects, each value read through {@code reader}, in document order. Null where
   * absent.
   */
  public static <T> Map<String, T> objectMap(
      final Map<String, Object> object,
      final String key,
      final Function<Map<String, Object>, T> reader) {
    final Map<String, Object> nested = object(object, key);
    if (nested == null) {
      return null;
    }
    final Map<String, T> out = new LinkedHashMap<>();
    for (final Map.Entry<String, Object> entry : nested.entrySet()) {
      if (!(entry.getValue() instanceof Map<?, ?> map)) {
        throw shape(key + "." + entry.getKey(), "an object", entry.getValue());
      }
      out.put(entry.getKey(), reader.apply(asObject(map)));
    }
    return out;
  }

  /** An object of scalars, each rendered as text, in document order. Null where absent. */
  public static Map<String, String> stringMap(final Map<String, Object> object, final String key) {
    final Map<String, Object> nested = object(object, key);
    if (nested == null) {
      return null;
    }
    final Map<String, String> out = new LinkedHashMap<>();
    for (final String name : nested.keySet()) {
      out.put(name, string(nested, name));
    }
    return out;
  }

  /**
   * An object passed through as parsed: text, {@link BigDecimal}, {@link Boolean}, nested {@link
   * Map} and {@link List}. For {@code extraData}, whose keys the gateway and its adapters define
   * rather than this library.
   */
  public static Map<String, Object> rawObject(final Map<String, Object> object, final String key) {
    return object(object, key);
  }

  /**
   * A request's {@code amount}: always a decimal string, never a JSON number, at the scale it was
   * given.
   */
  public static String amount(final BigDecimal value) {
    return value == null ? null : value.toPlainString();
  }

  private static BigDecimal parseDecimal(final String key, final String text) {
    try {
      return new BigDecimal(text.trim());
    } catch (NumberFormatException e) {
      throw new ShapeException("\"" + key + "\" must be a number, was \"" + text + "\"");
    }
  }

  private static ShapeException shape(final String key, final String expected, final Object value) {
    return new ShapeException("\"" + key + "\" must be " + expected + ", was " + describe(value));
  }

  private static String describe(final Object value) {
    return switch (value) {
      case null -> "null";
      case Map<?, ?> ignored -> "an object";
      case List<?> ignored -> "an array";
      case String ignored -> "text";
      case BigDecimal ignored -> "a number";
      case Boolean ignored -> "a boolean";
      default -> value.getClass().getSimpleName();
    };
  }

  /**
   * A document that parsed but does not have the shape a model needs: an object where text belongs,
   * a string where an array belongs. Raised so an unreadable response surfaces as an error rather
   * than as a null field a caller would act on.
   */
  public static final class ShapeException extends RuntimeException {

    private static final long serialVersionUID = 1L;

    public ShapeException(final String message) {
      super(message);
    }
  }

  @SuppressWarnings("unchecked")
  private static Map<String, Object> asObject(final Object value) {
    return (Map<String, Object>) value;
  }

  private static Object get(final Map<String, Object> object, final String key) {
    return object == null ? null : object.get(key);
  }

  private static void appendObject(final StringBuilder out, final Map<String, ?> fields) {
    out.append('{');
    boolean first = true;
    for (final Map.Entry<String, ?> entry : fields.entrySet()) {
      if (entry.getValue() == null) {
        continue;
      }
      if (!first) {
        out.append(',');
      }
      first = false;
      appendString(out, entry.getKey());
      out.append(':');
      appendValue(out, entry.getValue());
    }
    out.append('}');
  }

  private static void appendValue(final StringBuilder out, final Object value) {
    switch (value) {
      case null -> out.append("null");
      case String text -> appendString(out, text);
      case BigDecimal decimal -> out.append(decimal.toPlainString());
      case Boolean flag -> out.append(flag.toString());
      case Number number -> out.append(number.toString());
      case Map<?, ?> map -> appendObject(out, castKeys(map));
      case Iterable<?> items -> appendArray(out, items);
      default ->
          throw new IllegalArgumentException("no JSON rendering for " + value.getClass().getName());
    }
  }

  @SuppressWarnings("unchecked")
  private static Map<String, ?> castKeys(final Map<?, ?> map) {
    return (Map<String, ?>) map;
  }

  private static void appendArray(final StringBuilder out, final Iterable<?> items) {
    out.append('[');
    boolean first = true;
    for (final Object item : items) {
      if (!first) {
        out.append(',');
      }
      first = false;
      appendValue(out, item);
    }
    out.append(']');
  }

  private static void appendString(final StringBuilder out, final String value) {
    out.append('"');
    for (int i = 0; i < value.length(); i++) {
      final char c = value.charAt(i);
      switch (c) {
        case '"' -> out.append("\\\"");
        case '\\' -> out.append("\\\\");
        case '\b' -> out.append("\\b");
        case '\f' -> out.append("\\f");
        case '\n' -> out.append("\\n");
        case '\r' -> out.append("\\r");
        case '\t' -> out.append("\\t");
        default -> {
          if (c < 0x20) {
            out.append(String.format(Locale.ROOT, "\\u%04x", (int) c));
          } else {
            out.append(c);
          }
        }
      }
    }
    out.append('"');
  }

  /** Recursive descent over one document, depth-capped and refusing anything it cannot read. */
  private static final class Parser {

    private final String src;
    private int pos;
    private int depth;

    private Parser(final String src) {
      this.src = src;
    }

    private boolean atEnd() {
      return pos >= src.length();
    }

    private Object readValue() {
      skipWhitespace();
      if (atEnd()) {
        throw error("unexpected end of input where a value was expected");
      }
      return switch (src.charAt(pos)) {
        case '{' -> readObject();
        case '[' -> readArray();
        case '"' -> readString();
        case 't' -> readLiteral("true", Boolean.TRUE);
        case 'f' -> readLiteral("false", Boolean.FALSE);
        case 'n' -> readLiteral("null", null);
        default -> readNumber();
      };
    }

    private Map<String, Object> readObject() {
      enter();
      pos++;
      final Map<String, Object> out = new LinkedHashMap<>();
      skipWhitespace();
      if (!atEnd() && src.charAt(pos) == '}') {
        pos++;
        depth--;
        return out;
      }
      while (true) {
        skipWhitespace();
        if (atEnd() || src.charAt(pos) != '"') {
          throw error("expected a quoted object key");
        }
        final String key = readString();
        skipWhitespace();
        if (atEnd() || src.charAt(pos) != ':') {
          throw error("expected ':' after an object key");
        }
        pos++;
        // A duplicate key overwrites: RFC 8259 leaves the behaviour undefined, and last-wins is
        // what every mainstream parser does, so it is what a gateway would have been tested
        // against.
        out.put(key, readValue());
        skipWhitespace();
        if (atEnd()) {
          throw error("unterminated object");
        }
        final char c = src.charAt(pos);
        if (c == ',') {
          pos++;
          continue;
        }
        if (c == '}') {
          pos++;
          depth--;
          return out;
        }
        throw error("expected ',' or '}' in an object");
      }
    }

    private List<Object> readArray() {
      enter();
      pos++;
      final List<Object> out = new ArrayList<>();
      skipWhitespace();
      if (!atEnd() && src.charAt(pos) == ']') {
        pos++;
        depth--;
        return out;
      }
      while (true) {
        out.add(readValue());
        skipWhitespace();
        if (atEnd()) {
          throw error("unterminated array");
        }
        final char c = src.charAt(pos);
        if (c == ',') {
          pos++;
          continue;
        }
        if (c == ']') {
          pos++;
          depth--;
          return out;
        }
        throw error("expected ',' or ']' in an array");
      }
    }

    private String readString() {
      pos++;
      final StringBuilder out = new StringBuilder();
      while (true) {
        if (atEnd()) {
          throw error("unterminated string");
        }
        final char c = src.charAt(pos++);
        if (c == '"') {
          return out.toString();
        }
        if (c == '\\') {
          readEscape(out);
        } else if (c < 0x20) {
          throw errorAt(
              pos - 1,
              "unescaped control character U+"
                  + String.format(Locale.ROOT, "%04X", (int) c)
                  + " in a string");
        } else {
          out.append(c);
        }
      }
    }

    private void readEscape(final StringBuilder out) {
      if (atEnd()) {
        throw error("unterminated escape sequence");
      }
      final int at = pos;
      final char c = src.charAt(pos++);
      switch (c) {
        case '"' -> out.append('"');
        case '\\' -> out.append('\\');
        case '/' -> out.append('/');
        case 'b' -> out.append('\b');
        case 'f' -> out.append('\f');
        case 'n' -> out.append('\n');
        case 'r' -> out.append('\r');
        case 't' -> out.append('\t');
        // Each escape appends one UTF-16 code unit, so a surrogate PAIR written as two
        // consecutive escapes reassembles itself in the buffer with no special handling.
        case 'u' -> out.append(readHexQuad());
        default -> throw errorAt(at, "invalid escape \\" + c);
      }
    }

    private char readHexQuad() {
      if (pos + 4 > src.length()) {
        throw error("truncated \\u escape");
      }
      int value = 0;
      for (int i = 0; i < 4; i++) {
        final int digit = Character.digit(src.charAt(pos + i), 16);
        if (digit < 0) {
          throw errorAt(pos + i, "invalid hex digit in a \\u escape");
        }
        value = value * 16 + digit;
      }
      pos += 4;
      return (char) value;
    }

    private BigDecimal readNumber() {
      final int start = pos;
      if (!atEnd() && src.charAt(pos) == '-') {
        pos++;
      }
      if (atEnd() || !isDigit(src.charAt(pos))) {
        throw error("expected a number");
      }
      if (src.charAt(pos) == '0') {
        pos++;
        if (!atEnd() && isDigit(src.charAt(pos))) {
          throw error("a leading zero is not a valid number");
        }
      } else {
        while (!atEnd() && isDigit(src.charAt(pos))) {
          pos++;
        }
      }
      if (!atEnd() && src.charAt(pos) == '.') {
        pos++;
        requireDigits("expected a digit after the decimal point");
      }
      if (!atEnd() && (src.charAt(pos) == 'e' || src.charAt(pos) == 'E')) {
        pos++;
        if (!atEnd() && (src.charAt(pos) == '+' || src.charAt(pos) == '-')) {
          pos++;
        }
        requireDigits("expected a digit in the exponent");
      }
      return new BigDecimal(src.substring(start, pos));
    }

    private void requireDigits(final String message) {
      final int from = pos;
      while (!atEnd() && isDigit(src.charAt(pos))) {
        pos++;
      }
      if (pos == from) {
        throw error(message);
      }
    }

    private Object readLiteral(final String literal, final Object value) {
      if (!src.startsWith(literal, pos)) {
        throw error("expected " + literal);
      }
      pos += literal.length();
      return value;
    }

    private void enter() {
      depth++;
      if (depth > MAX_DEPTH) {
        throw error("nesting deeper than " + MAX_DEPTH + " levels");
      }
    }

    private void skipWhitespace() {
      while (!atEnd()) {
        final char c = src.charAt(pos);
        if (c != ' ' && c != '\t' && c != '\n' && c != '\r') {
          return;
        }
        pos++;
      }
    }

    private static boolean isDigit(final char c) {
      return c >= '0' && c <= '9';
    }

    private SyntaxException error(final String message) {
      return errorAt(pos, message);
    }

    private SyntaxException errorAt(final int at, final String message) {
      return new SyntaxException(message + " at offset " + at, at);
    }
  }

  /**
   * Malformed JSON, with the offset it went wrong at.
   *
   * <p>The offset is the whole point. A gateway that changes a field's shape and an attacker
   * probing a webhook endpoint both arrive as "could not parse", and only the position tells an
   * operator which of the two they are looking at.
   */
  public static final class SyntaxException extends RuntimeException {

    private final int offset;

    public SyntaxException(final String message, final int offset) {
      super(message);
      this.offset = offset;
    }

    /** Where in the document parsing stopped, counted in {@code char}s from zero. */
    public int offset() {
      return offset;
    }
  }
}
