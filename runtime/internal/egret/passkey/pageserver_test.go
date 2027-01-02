package passkey

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestAC17ThePageServerBuilds proves the page server of the browser tests builds: ./... skips a testdata folder, so
// nothing else in the Go checks would see it break.
func TestAC17ThePageServerBuilds(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "pageserver")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./testdata/pageserver") //nolint:gosec // fixed
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the page server: %v\n%s", err, out)
	}
}
