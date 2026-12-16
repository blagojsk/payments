package net.simonovski.payments.internal;

import static org.assertj.core.api.Assertions.assertThat;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.regex.Pattern;
import java.util.stream.IntStream;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

/**
 * Blank and trim are decided by Text, as Go decides them; Java's own white-space sets, and the
 * regex classes that follow them, never reach a decision.
 */
class BlankRuleGuardTest {

  private static final Pattern FORBIDDEN =
      Pattern.compile(
          "\\.(isBlank|trim|strip|stripLeading|stripTrailing)\\(\\)"
              + "|(?<!\\bText)::(isBlank|trim|strip|stripLeading|stripTrailing)\\b"
              + "|Character(\\.|::)(isWhitespace|isSpaceChar)\\b"
              + "|\\\\\\\\[sShHvV](?![A-Za-z0-9_])"
              + "|\\\\\\\\p\\{(Space|javaWhitespace|javaSpaceChar)\\}");

  /** The decimal reader keeps Java's set on purpose; Go's jsonx/reader.go mirrors it. */
  private static final Map<String, List<String>> ALLOWED_LINES =
      Map.of(
          "payments-bankart/src/main/java/net/simonovski/payments/bankart/internal/Json.java",
          List.of(
              "case String s when !s.isBlank() -> parseDecimal(key, s);",
              "return new BigDecimal(text.trim());"));

  private static final String TEXT =
      "payments-core/src/main/java/net/simonovski/payments/internal/Text.java";

  private static final int MAIN_FILE_FLOOR = 50;

  private static final String SIM_DIRECTORY = "/src/test/java/net/simonovski/payments/bankart/sim/";

  private record Hit(String relative, int line, String text) {

    boolean allowed() {
      return ALLOWED_LINES.getOrDefault(relative, List.of()).contains(text);
    }

    String describe() {
      return relative + ":" + line + ": " + text;
    }
  }

  @Test
  void noSourceDecidesBlankOrTrimWithJavasOwnWhiteSpace() throws IOException {
    final Path java = javaRoot();
    final List<Path> files;
    try (Stream<Path> walk = Files.walk(java)) {
      files =
          walk.filter(path -> path.toString().endsWith(".java"))
              .filter(path -> scanned(relativeTo(java, path)))
              .toList();
    }
    final List<Hit> hits = files.stream().flatMap(path -> hitsIn(java, path)).toList();

    assertThat(files.stream().filter(path -> relativeTo(java, path).contains("/src/main/")))
        .as("main sources scanned")
        .hasSizeGreaterThan(MAIN_FILE_FLOOR);
    assertThat(files.stream().filter(path -> relativeTo(java, path).contains(SIM_DIRECTORY)))
        .as("sim sources scanned")
        .isNotEmpty();
    assertThat(hits.stream().filter(Hit::allowed).map(Hit::describe).toList())
        .as("every allowlisted line is still in the source it excuses")
        .hasSize(ALLOWED_LINES.values().stream().mapToInt(List::size).sum());
    assertThat(hits.stream().filter(hit -> !hit.allowed()).map(Hit::describe).toList())
        .as("use Text.isBlank and Text.trim, which decide white space as Go does")
        .isEmpty();
  }

  @ParameterizedTest
  @ValueSource(
      strings = {
        "s.isBlank()",
        "s.trim()",
        "s.strip()",
        ".filter(String::isBlank)",
        ".map(s::trim)",
        ".map(String::strip)",
        "s.chars().allMatch(Character::isWhitespace)",
        "Character.isWhitespace(c)",
        "Character.isSpaceChar(c)",
        ".allMatch(Character::isSpaceChar)",
        "s.matches(\"\\\\s*\")",
        "s.split(\"\\\\S+\")",
        "s.replaceAll(\"[\\\\h]\", \"\")",
        "s.matches(\"\\\\v\")",
        "s.matches(\"\\\\p{Space}*\")",
        "s.matches(\"\\\\p{javaWhitespace}*\")",
        "s.matches(\"\\\\p{javaSpaceChar}*\")"
      })
  void forbidsEveryJavaWhiteSpaceDecision(final String line) {
    assertThat(FORBIDDEN.matcher(line).find()).as(line).isTrue();
  }

  @ParameterizedTest
  @ValueSource(
      strings = {
        ".anyMatch(Text::isBlank)",
        ".map(Text::trim)",
        "Text.isBlank(s)",
        "Text.trim(s)",
        "s.matches(\"\\\\d+\")",
        "\"\\\\sketch\"",
        "String text = \"a\\nb\";"
      })
  void allowsTheTextHelperAndUnrelatedCode(final String line) {
    assertThat(FORBIDDEN.matcher(line).find()).as(line).isFalse();
  }

  private static Path javaRoot() {
    final Path start = Path.of(System.getProperty("basedir", "")).toAbsolutePath().normalize();
    return Stream.iterate(start, Objects::nonNull, Path::getParent)
        .filter(BlankRuleGuardTest::isJavaRoot)
        .findFirst()
        .orElseThrow(
            () ->
                new AssertionError(
                    "no directory above "
                        + start
                        + " holds the pom of payments-core and payments-bankart"));
  }

  private static boolean isJavaRoot(final Path directory) {
    final Path pom = directory.resolve("pom.xml");
    if (!Files.isRegularFile(pom)) {
      return false;
    }
    try {
      final String text = Files.readString(pom);
      return text.contains("<module>payments-core</module>")
          && text.contains("<module>payments-bankart</module>");
    } catch (IOException e) {
      throw new UncheckedIOException(e);
    }
  }

  private static String relativeTo(final Path java, final Path path) {
    return java.relativize(path).toString().replace('\\', '/');
  }

  private static boolean scanned(final String relative) {
    final String[] parts = relative.split("/");
    if (parts.length < 3 || relative.equals(TEXT) || parts[0].equals("target")) {
      return false;
    }
    return parts[1].equals("src") && parts[2].equals("main")
        || parts[1].equals("src") && parts[2].equals("test") && relative.contains("/sim/");
  }

  private static Stream<Hit> hitsIn(final Path java, final Path path) {
    final String relative = relativeTo(java, path);
    final List<String> lines;
    try {
      lines = Files.readAllLines(path);
    } catch (IOException e) {
      throw new UncheckedIOException(e);
    }
    return IntStream.range(0, lines.size())
        .filter(i -> FORBIDDEN.matcher(lines.get(i)).find())
        .mapToObj(i -> new Hit(relative, i + 1, lines.get(i).strip()));
  }
}
