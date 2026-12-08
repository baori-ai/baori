package phasehwire_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

const ana = "ana@example.com"

func (g *guard) rows(t *testing.T, query string, args ...any) int {
	t.Helper()
	db, _, q := g.store.TableParts()
	var n int
	if err := db.QueryRowContext(context.Background(), q(query), args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// seedAna puts Ana in every version 14 table subject erasure covers: a filed happening (brain_happenings,
// brain_touches, brain_keys), a queued one (brain_waiting), a kept case (learning_cases) and an entry version.
func (g *guard) seedAna(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if filed := g.call("intake", "picture.file", "write", picture.HappeningWire(signup("evt_1", ana))); filed.err != nil {
		t.Fatal(filed.err)
	}
	if _, err := g.w.Picture().Queue(ctx, tenant, []brain.Happening{signup("evt_2", ana)}); err != nil {
		t.Fatal(err)
	}
	kept := learning.Case{Agent: refund, Run: runOne, Sort: learning.SortKept, Input: json.RawMessage(`{"email":"` +
		ana + `"}`), Answers: json.RawMessage(`[]`), Output: json.RawMessage(`{}`)}
	if err := g.cases().Keep(ctx, tenant, kept); err != nil {
		t.Fatal(err)
	}
	digest := memorytest.Digest(t, g.memory.Key, customer, ana)
	err := g.w.Versions.Record(ctx, hooks.Version{
		Ref:     hooks.EntryRef{Tenant: tenant, Family: hooks.FamilyMemory, Set: "customers", Entry: "e1"},
		Version: 1, Body: json.RawMessage(`{}`), SubjectKind: customer, SubjectDigest: digest, At: noonOf(),
		Provenance: hooks.Provenance{Origin: hooks.OriginRun, State: hooks.StateApproved},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// @obligation AC-40
// TestErasureCoversEveryVersion14Table erases Ana through subject:erase with every part wired and finds no row of
// hers left in brain_happenings, brain_touches, brain_waiting, brain_keys, learning_cases or entry_versions.
func TestErasureCoversEveryVersion14Table(t *testing.T) {
	g := wiredGuard(t)
	g.seedAna(t)
	tables := map[string]string{
		"brain_happenings": `SELECT COUNT(*) FROM brain_happenings`,
		brainTouches:       `SELECT COUNT(*) FROM brain_touches`,
		"brain_waiting":    `SELECT COUNT(*) FROM brain_waiting`,
		"brain_keys":       `SELECT COUNT(*) FROM brain_keys`,
		"learning_cases":   `SELECT COUNT(*) FROM learning_cases`,
		"entry_versions":   `SELECT COUNT(*) FROM entry_versions`,
	}
	for table, query := range tables {
		if g.rows(t, query) == 0 {
			t.Fatalf("%s holds no row of Ana before the erasure", table)
		}
	}
	service := &subjects.Service{Store: g.store, Memory: g.memory, Knowledge: g.know, Parts: g.w.Parts}
	erased, err := service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: ana})
	if err != nil {
		t.Fatal(err)
	}
	for table, query := range tables {
		t.Run(table, func(t *testing.T) {
			if left := g.rows(t, query); left != 0 {
				t.Errorf("%s still holds %d rows after the erasure %+v", table, left, erased.Parts)
			}
		})
	}
}
