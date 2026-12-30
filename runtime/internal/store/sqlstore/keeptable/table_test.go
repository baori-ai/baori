package keeptable_test

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/keeptable"
)

func TestAKeptReleaseStaysWhileItIsNeededAndNoLonger(t *testing.T) {
	held, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	db, _, q := held.TableParts()
	table := keeptable.New(db, q)
	keep := func(digest string, needed ...string) error {
		return table.Keep(t.Context(), keeptable.Keep{Digest: digest, Who: "sara", At: time.Now()}, needed)
	}
	for _, step := range []struct {
		digest       string
		needed, want []string
	}{
		{"a", []string{"a"}, []string{"a"}},
		{"a", []string{"a"}, []string{"a"}},
		{"b", []string{"a", "b"}, []string{"a", "b"}},
		{"c", []string{"b", "c"}, []string{"b", "c"}},
	} {
		if err := keep(step.digest, step.needed...); err != nil {
			t.Fatal(err)
		}
		if got, err := table.Load(t.Context()); err != nil || !slices.Equal(got, step.want) {
			t.Fatalf("keeping %s left %v, %v, want %v", step.digest, got, err, step.want)
		}
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if err := keep("d"); !errors.Is(err, keeptable.ErrUnreachable) {
		t.Errorf("a closed database gave %v", err)
	}
}

// @obligation AC-106
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC106APulledReleaseStaysPulledAndItsSecondPullSaysSo(t *testing.T) {
	held, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	db, _, q := held.TableParts()
	table := keeptable.New(db, q)
	pull := keeptable.Keep{Digest: "a", Who: "sara", At: time.Now()}
	if pulled, err := table.Pulled(t.Context(), "a"); err != nil || pulled {
		t.Fatalf("before any pull: %v, %v", pulled, err)
	}
	for _, before := range []bool{false, true} {
		if already, err := table.Pull(t.Context(), pull); err != nil || already != before {
			t.Fatalf("the pull said %v, %v, want %v", already, err, before)
		}
	}
	if pulled, err := table.Pulled(t.Context(), "a"); err != nil || !pulled {
		t.Fatalf("after the pull: %v, %v", pulled, err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := table.Pull(t.Context(), pull); !errors.Is(err, keeptable.ErrUnreachable) {
		t.Errorf("a closed database gave %v", err)
	}
}
