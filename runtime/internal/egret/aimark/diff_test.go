package aimark

import (
	"strings"
	"testing"
)

// apply rebuilds both sides of a diff, so a test can check it turns a into b.
func apply(edits []edit) ([]string, []string) {
	var a, b []string
	for _, e := range edits {
		if e.op != '+' {
			a = append(a, e.text)
		}
		if e.op != '-' {
			b = append(b, e.text)
		}
	}
	return a, b
}

func changed(edits []edit) int {
	n := 0
	for _, e := range edits {
		if e.op != ' ' {
			n++
		}
	}
	return n
}

// @obligation UE-27
// TestUE27TheLineDiffIsTheShortestEditScript proves the hand-written Myers diff turns a into b with the fewest added
// and removed lines on known cases.
func TestUE27TheLineDiffIsTheShortestEditScript(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"a b c", "a b c", 0},
		{"", "a b", 2},
		{"a b", "", 2},
		{"a b c a b b a", "c b a b a c", 5},
		{"a b c d", "a x c d", 2},
		{"one two three", "zero one two three four", 2},
	}
	for _, c := range cases {
		a, b := strings.Fields(c.a), strings.Fields(c.b)
		edits := lineDiff(a, b)
		gotA, gotB := apply(edits)
		if strings.Join(gotA, " ") != c.a || strings.Join(gotB, " ") != c.b || changed(edits) != c.want {
			t.Fatalf("%q to %q: got %d changes %v, want %d", c.a, c.b, changed(edits), edits, c.want)
		}
	}
}

// @obligation UE-27
// TestUE27TheLineDiffRebuildsBothSidesOfRandomFiles proves the diff of random files always rebuilds both files and
// never changes more lines than replacing the whole file would.
func TestUE27TheLineDiffRebuildsBothSidesOfRandomFiles(t *testing.T) {
	seed := uint32(7)
	next := func(n int) int {
		seed = seed*1664525 + 1013904223
		return int(seed>>16) % n
	}
	words := []string{"a", "b", "c", "d"}
	for range 300 {
		a, b := make([]string, next(30)), make([]string, next(30))
		for i := range a {
			a[i] = words[next(len(words))]
		}
		for i := range b {
			b[i] = words[next(len(words))]
		}
		edits := lineDiff(a, b)
		gotA, gotB := apply(edits)
		if strings.Join(gotA, " ") != strings.Join(a, " ") || strings.Join(gotB, " ") != strings.Join(b, " ") ||
			changed(edits) > len(a)+len(b) {
			t.Fatalf("%v to %v: got %v", a, b, edits)
		}
	}
}

// @obligation UE-27
// TestUE27AFileChangedPastTheEditLimitIsShownReplaced proves a file needing more than maxEdits edits is shown as all
// old lines removed and all new lines added.
func TestUE27AFileChangedPastTheEditLimitIsShownReplaced(t *testing.T) {
	a, b := make([]string, maxEdits), make([]string, maxEdits)
	for i := range a {
		a[i], b[i] = "old", "new"
	}
	edits := lineDiff(append([]string{"same"}, a...), append([]string{"same"}, b...))
	if changed(edits) != 2*maxEdits || edits[0].op != ' ' || edits[1].op != '-' || edits[len(edits)-1].op != '+' {
		t.Fatalf("got %d changes, want the middle replaced", changed(edits))
	}
}
