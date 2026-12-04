package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// literal matches a wiring built in a test, to the end of its first line of fields.
var literal = regexp.MustCompile(`wiring\{(?:\n\s*)?[^\n]*`)

// TestEveryTestWiringEndsWithItsTest proves each wiring a test builds carries a context that ends with the test. A
// wired connector sweeps its releases until that context ends, and the test clocks sleep no time, so a wiring with no
// context kept sweeping, and logging, after its test: under the Docker proofs the package lived for minutes and the
// sweeps filled the runner's memory.
func TestEveryTestWiringEndsWithItsTest(t *testing.T) {
	files, _ := filepath.Glob("*_test.go")
	built := 0
	for _, file := range files {
		text, err := os.ReadFile(file) //nolint:gosec // a test file of this package
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		for _, found := range literal.FindAllString(string(text), -1) {
			built++
			if !strings.Contains(found, "ctx:") {
				t.Errorf("%s builds a wiring with no context, so its sweep outlives the test: %s", file, found)
			}
		}
	}
	if built == 0 {
		t.Fatal("no test builds a wiring; the guard reads the wrong folder")
	}
}

// TestTheTestClocksStopASweepOnceItsContextEnds proves a sweep on a test clock stops when its context ends, though
// the clock sleeps no time while the context lives.
func TestTheTestClocksStopASweepOnceItsContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	if (chainClock{}).Sleep(ctx, time.Hour) != nil || (wireClock{}).Sleep(ctx, time.Hour) != nil {
		t.Fatal("a test clock refused to sleep while its context lived")
	}
	cancel()
	if (chainClock{}).Sleep(ctx, time.Hour) == nil || (wireClock{}).Sleep(ctx, time.Hour) == nil {
		t.Fatal("a test clock slept on after its context ended, so a sweep on it never stops")
	}
}
