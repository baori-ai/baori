package replay_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	memfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// relockMemory is the guard's memory for the relock page: three records of one memory, in digest order.
func relockMemory(t *testing.T) *memfake.Driver {
	t.Helper()
	driver := memfake.New()
	for _, digest := range []string{"d1", "d3", "d5"} {
		put := memwire.Put{Key: memoryKey("prefs", digest), Body: memwire.Body{Fields: map[string]any{fieldTone: "plain"}}}
		if _, err := driver.PutIfVersion(context.Background(), put); err != nil {
			t.Fatal(err)
		}
	}
	return driver
}

func relockDigests(page memwire.RelockPage) []string {
	digests := make([]string, 0, len(page.Records))
	for _, record := range page.Records {
		digests = append(digests, record.Key.SubjectDigest)
	}
	return digests
}

// prefsPage asks for a relock page of the prefs memory of the tenant's customers, at most limit records.
func prefsPage(limit int) memwire.RelockScan {
	return memwire.RelockScan{Tenant: tenant, Memory: "prefs", Kind: memoryKey("", "").SubjectKind, Limit: limit}
}

// trialOverRelock opens a trial over the guard's relock memory that deletes d1, adds d2, changes d3 and adds a record
// of another memory.
func trialOverRelock(t *testing.T, guard *memfake.Driver) memwire.Driver {
	t.Helper()
	ctx := context.Background()
	options, err := replay.Base{Memory: &memorystep.Store{Driver: guard}}.Options(ctx, replay.Trial{Tenant: tenant})
	if err != nil {
		t.Fatal(err)
	}
	m := options.Memory.Driver
	if _, err := m.Delete(ctx, memoryKey("prefs", "d1")); err != nil {
		t.Fatal(err)
	}
	for _, put := range []memwire.Put{
		{Key: memoryKey("prefs", "d2"), Body: warmTone()},
		{Key: memoryKey("prefs", "d3"), Body: warmTone(), Expected: 1},
		{Key: memoryKey("notes", "d4"), Body: warmTone()},
	} {
		if stored, err := m.PutIfVersion(ctx, put); err != nil || stored.Outcome != memwire.OutcomeStored {
			t.Fatalf("the trial's put of %v gave %+v (%v)", put.Key, stored, err)
		}
	}
	return m
}

// TestARelockPageShowsTheTrialOverTheGuardsMemory reads the relock page through a trial: a record the trial deleted is
// left out, one it changed is its own, one only the trial holds sorts into place, and a cut page keeps the trial's
// records that sort after it for a later page.
func TestARelockPageShowsTheTrialOverTheGuardsMemory(t *testing.T) {
	ctx := context.Background()
	guard := relockMemory(t)
	m := trialOverRelock(t, guard)
	whole, err := m.ScanRelock(ctx, prefsPage(0))
	if err != nil || !whole.Done || !slices.Equal(relockDigests(whole), []string{"d2", "d3", "d5"}) {
		t.Fatalf("the whole page is %v done %v (%v)", relockDigests(whole), whole.Done, err)
	}
	if whole.Records[1].Body.Fields[fieldTone] != toneWarm {
		t.Fatalf("the changed record reads %+v", whole.Records[1])
	}
	cut, err := m.ScanRelock(ctx, prefsPage(1))
	if err != nil || cut.Done || len(cut.Records) != 0 || cut.Next != "d1" {
		t.Fatalf("the cut page is %v done %v (%v)", relockDigests(cut), cut.Done, err)
	}
	if guarded, _ := guard.ScanRelock(ctx, prefsPage(0)); len(guarded.Records) != 3 {
		t.Fatalf("the guard's memory changed: %v", relockDigests(guarded))
	}
}

// brokenRelock is a guard memory driver whose relock scan cannot be read.
type brokenRelock struct{ memwire.Driver }

func (brokenRelock) ScanRelock(context.Context, memwire.RelockScan) (memwire.RelockPage, error) {
	return memwire.RelockPage{}, errBroken
}

// TestARelockPageFailsWhenTheGuardsMemoryCannotBeRead gives the guard memory's error for a relock page.
func TestARelockPageFailsWhenTheGuardsMemoryCannotBeRead(t *testing.T) {
	ctx := context.Background()
	base := replay.Base{Memory: &memorystep.Store{Driver: brokenRelock{memfake.New()}}}
	options, err := base.Options(ctx, replay.Trial{Tenant: tenant})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := options.Memory.Driver.ScanRelock(ctx, memwire.RelockScan{Tenant: tenant}); !errors.Is(err, errBroken) {
		t.Fatalf("a relock page over a broken memory gave %v", err)
	}
}
