package sqlstore

import "testing"

func TestPlaceholdersAreNumberedForADialectThatNumbersThem(t *testing.T) {
	numbered := &Store{d: Dialect{Numbered: true}}
	if got := numbered.q(`a = ? AND b = ?`); got != `a = $1 AND b = $2` {
		t.Fatalf("got %s", got)
	}
	if got := (&Store{}).q(`a = ?`); got != `a = ?` {
		t.Fatalf("got %s", got)
	}
}
