package net.simonovski.payments.bankart;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;

/**
 * Loads the recorded payloads under {@code testdata/bankart/fixtures}, each copied from the
 * published docs.
 *
 * <p>They live in the repository's root {@code testdata/} rather than under this module, so the
 * Java and Go suites read the very same files and cannot drift. The directory is found by walking
 * up from the working directory, which is the module's own directory under both Maven and an IDE.
 */
public final class Fixtures {

  private Fixtures() {}

  public static String load(final String name) {
    Path file = testdata().resolve("bankart").resolve("fixtures").resolve(name);
    try {
      return Files.readString(file, StandardCharsets.UTF_8);
    } catch (IOException e) {
      throw new IllegalStateException("Could not read fixture " + name + " at " + file, e);
    }
  }

  /** The root {@code testdata/}, shared with the Go tests. */
  public static Path testdata() {
    for (Path dir = Path.of("").toAbsolutePath(); dir != null; dir = dir.getParent()) {
      Path candidate = dir.resolve("testdata");
      if (Files.isDirectory(candidate)) {
        return candidate;
      }
    }
    throw new IllegalStateException("testdata not found above " + Path.of("").toAbsolutePath());
  }
}
