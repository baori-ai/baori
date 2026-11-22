package hooks_test

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

// otherPredicate is a readability decision made by hand over a learning block instead of through the hooks.
var otherPredicate = regexp.MustCompile(`Learning\.State\s*[!=]=|[!=]=\s*\S*Learning\.State|` +
	`Learning\s*==\s*nil\s*\|\||Learning\s*!=\s*nil\s*&&|"waiting"\s*[!=]=|[!=]=\s*"waiting"`)

// readPaths are the read paths of memory, knowledge rank and the guard, each deciding readability through the hooks.
func readPaths() map[string]string {
	return map[string]string{
		"internal/knowledge/rank/rank.go": "hooks.ReadablePassage(",
		"internal/hooks/memory.go":        "Readable(",
		"internal/hooks/knowledge.go":     "ReadablePassage(",
		"internal/subjects/subjects.go":   "hooks.Readable(",
	}
}

// @obligation AC-32
// TestOnePredicateDecidesReadability walks every Go source of the guard: each read path of memory, knowledge rank and
// the guard calls hooks.Readable or hooks.ReadablePassage, and no source outside hooks.go decides readability by hand.
func TestOnePredicateDecidesReadability(t *testing.T) {
	guard := os.DirFS("../..")
	callsThePredicate(t, guard)
	walked := 0
	err := fs.WalkDir(guard, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		walked++
		if path == "internal/hooks/hooks.go" {
			return nil
		}
		return scanned(t, guard, path)
	})
	if err != nil || walked < 100 {
		t.Fatalf("the walk read %d sources: %v", walked, err)
	}
}

// callsThePredicate reports each read path that does not call the hooks' predicate.
func callsThePredicate(t *testing.T, guard fs.FS) {
	t.Helper()
	for path, call := range readPaths() {
		source, err := fs.ReadFile(guard, path)
		if err != nil || !strings.Contains(string(source), call) {
			t.Errorf("the read path %s does not call %s (%v)", path, call, err)
		}
	}
}

// scanned reports each line of a source that decides readability by hand.
func scanned(t *testing.T, guard fs.FS, path string) error {
	t.Helper()
	source, err := fs.ReadFile(guard, path)
	if err != nil {
		return err
	}
	for at, line := range strings.Split(string(source), "\n") {
		if otherPredicate.MatchString(line) {
			t.Errorf("%s:%d decides readability by hand: %s", path, at+1, strings.TrimSpace(line))
		}
	}
	return nil
}

// @obligation AC-32
// TestTheReadabilityScanCatchesAHandMadePredicate holds the scan to the shapes a hand-made predicate takes.
func TestTheReadabilityScanCatchesAHandMadePredicate(t *testing.T) {
	for _, line := range []string{
		`if record.Body.Envelope.Learning.State == "approved" {`,
		`return p.Learning == nil || ok`,
		`if l.State != "waiting" {`,
		`return "approved" == passage.Learning.State`,
	} {
		if !otherPredicate.MatchString(line) {
			t.Errorf("the scan missed %s", line)
		}
	}
	if otherPredicate.MatchString(`if hooks.ReadablePassage(passage) {`) {
		t.Error("the scan flags the hooks predicate itself")
	}
}
