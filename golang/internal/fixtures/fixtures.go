// Package fixtures reads the recorded payloads and signature vectors under the repository's root testdata/, which
// the Go tests share with the Java ones, so the two can never drift.
package fixtures

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Dir is the absolute path of the root testdata/, found from this source file's own location so it does not depend
// on which package's tests are running.
func Dir() string {
	// runtime.Caller(0) cannot fail for a frame that is running; if the path were empty, Load would panic below.
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "testdata")
}

// Load reads testdata/<name> as text. It panics when the file is missing, since a test that cannot find its
// fixture has nothing to say.
func Load(name string) string {
	data, err := os.ReadFile(filepath.Join(Dir(), filepath.FromSlash(name)))
	if err != nil {
		panic(fmt.Errorf("fixtures: %w", err))
	}
	return string(data)
}

// Bankart reads testdata/bankart/fixtures/<name>.
func Bankart(name string) string { return Load("bankart/fixtures/" + name) }
