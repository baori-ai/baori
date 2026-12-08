package conformance

import (
	"context"
	"reflect"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// scanRelock fills one memory with seven subjects beside records it must never page (another memory, another kind,
// another tenant), then pages it three at a time: every record once, in digest order, the last page done.
func scanRelock(t suite.T, d wire.Driver) {
	t.Helper()
	want := []string{"d1", "d2", "d3", "d4", "d5", "d6", "d7"}
	for _, digest := range []string{"d4", "d7", "d1", "d6", "d3", "d5", "d2"} {
		put(t, d, keyOf(tenantA, notes, digest), 0, nil)
	}
	put(t, d, keyOf(tenantA, orders, "d0"), 0, nil)
	put(t, d, keyOf(tenantB, notes, "d0"), 0, nil)
	other := keyOf(tenantA, notes, "d0")
	other.SubjectKind = "order"
	put(t, d, other, 0, nil)
	var seen []string
	after := ""
	for page := 1; after != "" || page == 1; page++ {
		after = relockPage(t, d, page, after, &seen)
	}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("paged %v, want %v", seen, want)
	}
}

// relockPage reads one page of three after the cursor, adds its digests to seen, and gives the next cursor, empty
// when the page is the last.
func relockPage(t suite.T, d wire.Driver, page int, after string, seen *[]string) string {
	t.Helper()
	got, err := d.ScanRelock(context.Background(), wire.RelockScan{
		Tenant: tenantA, Memory: notes, Kind: kind, After: after, Limit: 3,
	})
	if err != nil || len(got.Records) > 3 || page > 3 {
		t.Fatalf("page %d: %d records, done %v (%v)", page, len(got.Records), got.Done, err)
	}
	for _, record := range got.Records {
		if record.Key != keyOf(tenantA, notes, record.Key.SubjectDigest) || record.Version != 1 {
			t.Fatalf("page %d holds %+v", page, record.Key)
		}
		*seen = append(*seen, record.Key.SubjectDigest)
	}
	if got.Done {
		return ""
	}
	if len(*seen) == 0 || got.Next != (*seen)[len(*seen)-1] {
		t.Fatalf("page %d: next %q does not name its last digest", page, got.Next)
	}
	return got.Next
}

// replaces moves a record to a new key with Replaces, then moves another onto a key a newer record already holds,
// then tries to replace a record of another tenant.
func replaces(t suite.T, d wire.Driver) {
	t.Helper()
	ctx := context.Background()
	old, moved := keyOf(tenantA, notes, "old"), keyOf(tenantA, notes, "new")
	put(t, d, old, 0, nil)
	stored, err := d.PutIfVersion(ctx, wire.Put{Key: moved, Body: bodyOf("moved"), Replaces: &old})
	if err != nil || stored.Outcome != wire.OutcomeStored {
		t.Fatalf("moving: %+v (%v)", stored, err)
	}
	holds(t, d, moved, old, "moved")
	stale := keyOf(tenantA, notes, "stale")
	put(t, d, stale, 0, nil)
	lost, err := d.PutIfVersion(ctx, wire.Put{Key: moved, Body: bodyOf("stale"), Replaces: &stale})
	if err != nil || lost.Outcome != wire.OutcomeConflict || lost.Version != 1 {
		t.Fatalf("onto a newer record: %+v (%v), want a conflict at version 1", lost, err)
	}
	holds(t, d, moved, stale, "moved")
	other := keyOf(tenantB, notes, "old")
	put(t, d, other, 0, nil)
	_, err = d.PutIfVersion(ctx, wire.Put{Key: moved, Expected: 1, Body: bodyOf("x"), Replaces: &other})
	if _, found, _ := d.Get(ctx, other); err == nil || !found {
		t.Fatalf("a put replacing a record of another tenant answered %v, and the record is kept %v", err, found)
	}
}

// holds checks the record at key holds the body of agent and the replaced record is gone.
func holds(t suite.T, d wire.Driver, key, replaced wire.Key, agent string) {
	t.Helper()
	record, found, err := d.Get(context.Background(), key)
	if err != nil || !found || !reflect.DeepEqual(record.Body, bodyOf(agent)) {
		t.Fatalf("%s holds %+v (found %v, %v), want the body of %s", key.SubjectDigest, record.Body.Fields, found, err,
			agent)
	}
	if _, left, _ := d.Get(context.Background(), replaced); left {
		t.Fatalf("the replaced record %s is left", replaced.SubjectDigest)
	}
}
