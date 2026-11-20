package egret

import (
	"path/filepath"
	"testing"
	"time"
)

// @obligation AC-4
// AC-4: the zero state holds nothing, so a document of any sequence number is not applied until trust and a newer
// number are both present.
func TestAc4TheZeroStateAcceptsNothing(t *testing.T) {
	var state State
	if state.Accepts(DesiredStream, SeqAt(time.Unix(1, 0))) {
		t.Fatalf("the zero state accepted a document while untrusted")
	}
	if state.Accepts(SnapshotStream, SeqAt(time.Unix(1, 0))) {
		t.Fatalf("the zero state accepted a snapshot while untrusted")
	}
}

func TestFileStoreRoundTripsState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store := NewFileStore(path)
	loaded, err := store.Load()
	if err != nil || loaded.Trust != Pending {
		t.Fatalf("a missing file is not the zero state: %+v %v", loaded, err)
	}
	want := State{Trust: Confirmed, ServerFingerprint: "aa", Desired: Mark{Seq: 7, Hash: "h"}}
	if err := store.Save(want); err != nil {
		t.Fatalf("saving: %v", err)
	}
	back, err := store.Load()
	if err != nil || back.Desired.Seq != 7 || back.Trust != Confirmed {
		t.Fatalf("round trip lost data: %+v %v", back, err)
	}
}

func TestAppliedAdvancesTheRightStream(t *testing.T) {
	state := State{Trust: Confirmed}
	state = state.Applied(DesiredStream, 5, "d")
	state = state.Applied(SnapshotStream, 9, "s")
	if state.Desired.Seq != 5 || state.Snapshot.Seq != 9 {
		t.Fatalf("applied wrote the wrong stream: %+v", state)
	}
	if !state.Accepts(DesiredStream, 6) || state.Accepts(DesiredStream, 5) {
		t.Fatalf("accepts after applied is wrong")
	}
}

func TestMemoryStoreHolds(t *testing.T) {
	var store MemoryStore
	if err := store.Save(State{Trust: Confirmed}); err != nil {
		t.Fatalf("saving: %v", err)
	}
	back, err := store.Load()
	if err != nil || back.Trust != Confirmed {
		t.Fatalf("memory store lost data: %+v %v", back, err)
	}
}

func TestFileStoreLoadAndSaveSurfaceIOErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := NewFileStore(dir).Load(); err == nil {
		t.Fatalf("loading a directory did not error")
	}
	if err := NewFileStore(filepath.Join(dir, "missing", "state.json")).Save(State{}); err == nil {
		t.Fatalf("saving into a missing directory did not error")
	}
}

func TestFileStoreRefusesBadJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := writeFile(path, "{not json"); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	if _, err := NewFileStore(path).Load(); err == nil {
		t.Fatalf("a broken file was read as state")
	}
}
