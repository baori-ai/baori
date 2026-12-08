package wire_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// @obligation AC-46
// TestRelockScanPagesAreBoundedAndCutAtTheCursor proves a scan's page size stays within 1..MaxRelockLimit, a page
// holds the extra record only to say it is not the last, and a page's message always carries its records.
func TestRelockScanPagesAreBoundedAndCutAtTheCursor(t *testing.T) {
	for _, limit := range []int{-1, 0, wire.MaxRelockLimit + 1} {
		if got := (wire.RelockScan{Limit: limit}).Bounded(); got != wire.MaxRelockLimit {
			t.Fatalf("a limit of %d gave a page of %d", limit, got)
		}
	}
	if got := (wire.RelockScan{Limit: 2}).Bounded(); got != 2 {
		t.Fatalf("a limit of 2 gave a page of %d", got)
	}
	found := []wire.Record{
		{Key: wire.Key{SubjectDigest: "a"}}, {Key: wire.Key{SubjectDigest: "b"}}, {Key: wire.Key{SubjectDigest: "c"}},
	}
	more := wire.PageOf(wire.RelockScan{Limit: 2}, found)
	if more.Done || more.Next != "b" || len(more.Records) != 2 {
		t.Fatalf("a page that is not the last gave %+v", more)
	}
	last := wire.PageOf(wire.RelockScan{Limit: 3}, found)
	if !last.Done || last.Next != "" || len(last.Records) != 3 {
		t.Fatalf("the last page gave %+v", last)
	}
	checkAnswers(t, more)
}

// checkAnswers holds a page's message to carry its records and cursor, and an empty page's to carry an empty list.
func checkAnswers(t *testing.T, more wire.RelockPage) {
	t.Helper()
	empty := wire.RelockPage{Done: true}.Answer()
	if empty.Records == nil || empty.Done == nil || !*empty.Done || empty.Call != wire.CallScanRelock {
		t.Fatalf("an empty page answered %+v", empty)
	}
	if page := more.Answer(); page.Next != "b" || *page.Done || len(page.Records) != 2 {
		t.Fatalf("a page answered %+v", page)
	}
}

// @obligation AC-48
// TestAPutMayOnlyReplaceARecordOfItsOwnTenant proves a put that replaces a record says so, one that replaces nothing
// or only itself does not, and a replace into another tenant is refused with ErrReplaces.
func TestAPutMayOnlyReplaceARecordOfItsOwnTenant(t *testing.T) {
	key := wire.Key{Tenant: "default", Memory: "m", SubjectKind: customerKind, SubjectDigest: "a"}
	older := wire.Key{Tenant: "default", Memory: "m", SubjectKind: customerKind, SubjectDigest: "b"}
	other := wire.Key{Tenant: "other", Memory: "m", SubjectKind: customerKind, SubjectDigest: "b"}
	for name, c := range map[string]struct {
		put  wire.Put
		want bool
		err  error
	}{
		"nothing":  {wire.Put{Key: key}, false, nil},
		"itself":   {wire.Put{Key: key, Replaces: &key}, false, nil},
		"an older": {wire.Put{Key: key, Replaces: &older}, true, nil},
		"another":  {wire.Put{Key: key, Replaces: &other}, false, wire.ErrReplaces},
	} {
		got, err := c.put.CheckReplaces()
		if got != c.want || !errors.Is(err, c.err) {
			t.Fatalf("%s: gave %v, %v", name, got, err)
		}
	}
}
