package net.simonovski.payments.internal;

/**
 * NOT API. Blank and trim decided as the Go module does, so both libraries accept the same input.
 */
public final class Text {

  private Text() {}

  /** True for null, empty, or only characters for which Go's unicode.IsSpace is true. */
  public static boolean isBlank(final String value) {
    return value == null || value.codePoints().allMatch(Text::isSpace);
  }

  /** Go's strings.TrimSpace: strips leading and trailing Go white space. Null stays null. */
  public static String trim(final String value) {
    if (value == null) {
      return null;
    }
    int start = 0;
    int end = value.length();
    while (start < end && isSpace(value.codePointAt(start))) {
      start += Character.charCount(value.codePointAt(start));
    }
    while (end > start && isSpace(value.codePointBefore(end))) {
      end -= Character.charCount(value.codePointBefore(end));
    }
    return value.substring(start, end);
  }

  private static boolean isSpace(final int codePoint) {
    return (codePoint >= 0x09 && codePoint <= 0x0D)
        || (codePoint >= 0x2000 && codePoint <= 0x200A)
        || switch (codePoint) {
          case 0x20, 0x85, 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000 -> true;
          default -> false;
        };
  }
}
