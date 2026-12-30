package runsearch_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
)

const releaseField = `COALESCE(json_extract(doc, '$.releaseDigest'), '')`

// @obligation AC-100 AC-104
func TestAC100TheRunsThatAreNotFinishedAreCountedAndListedByTheirRelease(t *testing.T) {
	db, search := searchDB(t)
	digest := "sha256:" + strings.Repeat("a", 64)
	doc := `{"releaseDigest":"` + digest + `"}`
	if _, err := db.ExecContext(t.Context(), `INSERT INTO runs (id, status, created, doc, plan, agent) VALUES
		('w1', 'waiting', 5, ?, '{}', 'refund'), ('w2', 'parked', 7, ?, '{}', 'refund'),
		('w3', 'waiting', 3, '{}', '{}', 'refund'), ('w4', 'completed', 1, ?, '{}', 'refund')`, doc, doc, doc); err != nil {
		t.Fatal(err)
	}
	pins, err := search.Pinned(t.Context(), releaseField)
	if err != nil || len(pins.Releases) != 1 || pins.Unrecorded.Runs != 1 {
		t.Fatalf("AC-100 the pins are %+v, %v", pins, err)
	}
	if want := (store.PinnedRelease{Digest: digest, Runs: 2, Oldest: time.Unix(0, 5).UTC()}); pins.Releases[0] != want {
		t.Errorf("AC-100 the release is %+v, want %+v", pins.Releases[0], want)
	}
	for after, want := range map[string][]string{"": {"w1"}, "w1": {"w2"}, "w2": {}} {
		ids, err := search.On(t.Context(), releaseField, digest, runsearch.Page{After: after, Limit: 1})
		if err != nil || !slices.Equal(ids, want) {
			t.Errorf("AC-104 the runs after %q are %v, %v, want %v", after, ids, err, want)
		}
	}
}

func TestARunThatDoesNotReadOrAClosedDatabaseFailsThePins(t *testing.T) {
	db, search := searchDB(t)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `INSERT INTO runs (id, status, created, doc, plan, agent)
		VALUES ('w1', 'waiting', 'never', '{}', '{}', 'refund')`); err != nil {
		t.Fatal(err)
	}
	if _, err := search.Pinned(ctx, releaseField); err == nil {
		t.Error("a run with no time was counted")
	}
	_ = db.Close()
	if _, err := search.Pinned(ctx, releaseField); err == nil {
		t.Error("a closed database counted the runs")
	}
	if _, err := search.On(ctx, releaseField, "a", runsearch.Page{Limit: 1}); err == nil {
		t.Error("a closed database listed the runs")
	}
}
