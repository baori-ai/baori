package version_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/stricter"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/version"
)

func ver(t *testing.T, s string) suite.Version {
	t.Helper()
	v, err := suite.ParseVersion(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// @obligation AC-39
func TestAC39TwoServersOnTheSameVersionAgreeOnIt(t *testing.T) {
	got, err := version.Agree(ver(t, "2026.12"), ver(t, "2026.12"), "2026.12")
	if err != nil || got != ver(t, "2026.12") {
		t.Fatalf("same version gave %v, %v", got, err)
	}
}

// @obligation AC-40
// TestAC40ANewerAndAnOlderServerAgreeOnTheOlder proves two servers agree on the older version. 2027.1 compares as
// integers, so it is newer than 2026.12 and the text order does not matter.
func TestAC40ANewerAndAnOlderServerAgreeOnTheOlder(t *testing.T) {
	floor := ver(t, "2026.12")
	newer, older := ver(t, "2027.1"), ver(t, "2026.12")
	if got, err := version.Agree(newer, floor, "2026.12"); err != nil || got != older {
		t.Fatalf("newer receiver gave %v, %v", got, err)
	}
	if got, err := version.Agree(older, floor, "2027.1"); err != nil || got != older {
		t.Fatalf("older receiver gave %v, %v", got, err)
	}
}

// @obligation AC-41
func TestAC41ABelowFloorOrMissingVersionIsRefusedWithOneSentence(t *testing.T) {
	own, floor := ver(t, "2027.3"), ver(t, "2027.1")
	for _, theirs := range []string{"2026.12", "", "not-a-version", "2027"} {
		_, err := version.Agree(own, floor, theirs)
		var refusal *cryptojob.Refusal
		if !errors.Is(err, cryptojob.ErrBelowFloor) || !errors.As(err, &refusal) {
			t.Fatalf("%q gave %v", theirs, err)
		}
		text := err.Error()
		if !strings.Contains(text, "2027.1") || !strings.Contains(text, "update the older server") ||
			strings.Contains(text, "\n") {
			t.Fatalf("%q gave a sentence that does not name the floor and the fix: %s", theirs, text)
		}
	}
	_, err := version.Agree(own, floor, "2026.12")
	if !strings.Contains(err.Error(), "2026.12") {
		t.Fatalf("the sentence does not name the sender's version: %v", err)
	}
}

// @obligation AC-43
// TestAC43TheFloorIsTheReceiversOwnAndNeverTheSenders proves a sender below the receiver's floor is refused, whatever
// floor the sender holds: Agree takes none.
func TestAC43TheFloorIsTheReceiversOwnAndNeverTheSenders(t *testing.T) {
	loaded, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := version.Floor(loaded, nil); got != loaded.Floor {
		t.Fatalf("no setting gave %v, want the suite floor %v", got, loaded.Floor)
	}
	higher, lower := ver(t, "2099.1"), ver(t, "2000.1")
	if got := version.Floor(loaded, &stricter.Setting{Floor: &higher}); got != higher {
		t.Fatalf("a stricter floor gave %v", got)
	}
	if got := version.Floor(loaded, &stricter.Setting{Floor: &lower}); got != loaded.Floor {
		t.Fatalf("a lower floor weakened the suite: %v", got)
	}
	_, err = version.Agree(loaded.Version, version.Floor(loaded, nil), "2000.1")
	if !errors.Is(err, cryptojob.ErrBelowFloor) {
		t.Fatalf("a sender below the receiver's floor gave %v", err)
	}
}
