package store_test

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func digestNumbered(n int) string {
	hex := strconv.Itoa(n)
	return "sha256:" + strings.Repeat("a", 64-len(hex)) + hex
}

// @obligation AC-100
func TestAC100ThePinsAreTheOldestHundredReleasesAndWhatNamesNoneIsCountedApart(t *testing.T) {
	at := time.Unix(1000, 0).UTC()
	counted := []store.PinnedRelease{
		{Digest: "", Runs: 2, Oldest: at}, {Digest: "sha256:short", Runs: 1, Oldest: at.Add(-time.Hour)},
	}
	for n := range store.PinnedLimit + 1 {
		counted = append(counted, store.PinnedRelease{
			Digest: digestNumbered(n), Runs: 1, Oldest: at.Add(-time.Duration(n/2) * time.Minute),
		})
	}
	got := store.PinnedOf(counted)
	if !got.More || len(got.Releases) != store.PinnedLimit || got.Unrecorded.Runs != 3 ||
		!got.Unrecorded.Oldest.Equal(at.Add(-time.Hour)) {
		t.Fatalf("AC-100 the pins are %d releases, more %v, unrecorded %+v", len(got.Releases), got.More, got.Unrecorded)
	}
	if first, second := got.Releases[0].Digest, got.Releases[1].Digest; first != digestNumbered(store.PinnedLimit) ||
		second != digestNumbered(store.PinnedLimit-2) {
		t.Errorf("AC-100 the oldest are %s and %s", first, second)
	}
	if few := store.PinnedOf(counted[2:4]); few.More || few.Unrecorded.Runs != 0 {
		t.Errorf("AC-100 two releases gave %+v", few)
	}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestAnOperationTakesItsAnswerOnceAndNothingAfterIt(t *testing.T) {
	answered := store.Outcome{Status: store.OpDone, Answer: json.RawMessage(`{"id":1}`), Facts: &store.AnswerFacts{}}
	op := store.Operation{ID: "op", Status: store.OpPending}
	for _, outcome := range []store.Outcome{{Status: store.OpDone}, answered} {
		if err := op.Take(outcome); err != nil {
			t.Fatal(err)
		}
	}
	if string(op.Answer) != `{"id":1}` || op.Facts == nil {
		t.Fatalf("the operation keeps %+v", op)
	}
	failed := store.Operation{ID: "op", Status: store.OpFailed}
	if err := errors.Join(op.Take(answered)); !errors.Is(err, store.ErrSettled) {
		t.Errorf("a second answer gave %v", err)
	}
	if err := failed.Take(answered); !errors.Is(err, store.ErrSettled) {
		t.Errorf("an answer of a failed operation gave %v", err)
	}
	settled := error(&store.SettledOperation{Operation: op})
	if !errors.Is(settled, store.ErrSettled) || !strings.Contains(settled.Error(), "operation op") {
		t.Errorf("the refusal reads %v", settled)
	}
	if store.EraseOperation(&op); op.Answer != nil || op.Facts != nil {
		t.Errorf("an erased operation keeps %+v", op)
	}
}

func TestALeaseIsFreeForItsHolderAndOnceItLapsed(t *testing.T) {
	now := time.Unix(1000, 0)
	held := store.Lease{Holder: "one", Until: now.Add(time.Second)}
	for name, got := range map[string]bool{
		"nobody holds it": store.LeaseFree(held, false, "two", now),
		"it is theirs":    store.LeaseFree(held, true, "one", now),
		"it lapsed":       store.LeaseFree(held, true, "two", held.Until),
		"another's":       !store.LeaseFree(held, true, "two", now),
	} {
		if !got {
			t.Errorf("%s: the lease reads wrong", name)
		}
	}
	first := store.ControlState{Revision: 4}
	if store.Stale(first, store.ControlState{Revision: 5}) || !store.Stale(first, store.ControlState{Revision: 4}) {
		t.Error("only the next revision is not stale")
	}
	if got := store.ReReadCopy("docs", "m2"); got != "docs@m2" {
		t.Errorf("the copy of a re-read is %q", got)
	}
}
