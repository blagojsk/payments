package net.simonovski.payments.internal;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.Arrays;
import java.util.Set;
import java.util.TreeSet;
import java.util.stream.Collectors;
import java.util.stream.IntStream;
import org.junit.jupiter.api.Test;

class TextTest {

  private static final int[] GO_SPACE = {
    0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x20, 0x85, 0xA0, 0x1680, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004,
    0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000
  };

  @Test
  void aCodePointIsBlankExactlyWhenGoCallsItSpace() {
    final Set<Integer> blank =
        IntStream.rangeClosed(0, Character.MAX_CODE_POINT)
            .filter(codePoint -> Text.isBlank(new String(Character.toChars(codePoint))))
            .boxed()
            .collect(Collectors.toCollection(TreeSet::new));
    final Set<Integer> expected =
        Arrays.stream(GO_SPACE).boxed().collect(Collectors.toCollection(TreeSet::new));
    assertThat(blank).isEqualTo(expected);
  }

  @Test
  void nullEmptyAndAnyRunOfSpaceAreBlank() {
    assertThat(Text.isBlank(null)).isTrue();
    assertThat(Text.isBlank("")).isTrue();
    assertThat(Text.isBlank(" \u00a0\u3000\t\r\n\u2007")).isTrue();
  }

  @Test
  void aStringWithAnyOtherCharacterIsNotBlank() {
    assertThat(Text.isBlank(" a ")).isFalse();
    assertThat(Text.isBlank("\u001c")).isFalse();
    assertThat(Text.isBlank("\u200b")).isFalse();
    assertThat(Text.isBlank("\u00a0\u001f\u00a0")).isFalse();
  }

  @Test
  void trimStripsGoSpaceFromBothEndsOnly() {
    assertThat(Text.trim("\u00a0 \u2007a b\u3000\n")).isEqualTo("a b");
    assertThat(Text.trim("\u001ca\u001c")).isEqualTo("\u001ca\u001c");
    assertThat(Text.trim("\u00a0\u3000")).isEmpty();
    assertThat(Text.trim("")).isEmpty();
    assertThat(Text.trim(null)).isNull();
  }
}
