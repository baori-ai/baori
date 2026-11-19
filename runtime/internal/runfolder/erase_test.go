package runfolder

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// broken is a folder that fails one of its calls.
type broken struct {
	*Inside
	failGet, failList, failRemove bool
}

var errBroken = errors.New("the disk is gone")

func (b broken) Get(ctx context.Context, run, name string) ([]byte, error) {
	if b.failGet {
		return nil, errBroken
	}
	return b.Inside.Get(ctx, run, name)
}

func (b broken) List(ctx context.Context, run string) ([]string, error) {
	if b.failList {
		return nil, errBroken
	}
	return b.Inside.List(ctx, run)
}

func (b broken) Remove(ctx context.Context, run, name string) error {
	if b.failRemove {
		return errBroken
	}
	return b.Inside.Remove(ctx, run, name)
}

func TestAC30OnlyARunStillGoingIsLive(t *testing.T) {
	for status, want := range map[string]bool{
		store.RunRunning: true, store.RunParked: true, store.RunQueued: true, store.RunWaiting: true, store.RunHeld: true,
		store.RunCompleted: false, store.RunFailed: false, store.RunStopped: false,
	} {
		if Live(status) != want {
			t.Errorf("Live(%s) is not %v", status, want)
		}
	}
}

func TestAC30APendingErasureFinishesOnlyOnceTheRunEndsAndOnlyOnce(t *testing.T) {
	ctx := context.Background()
	folder := NewInside()
	erased := 0
	runs := records{run: store.Run{ID: "run_1", Status: store.RunParked}}
	x := Indexer{Folder: folder, Runs: runs, EraseRun: func(string) error { erased++; return nil }}
	if err := x.Hold(ctx, "run_1", "owner", time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := x.Moved(ctx, "run_1"); err != nil || erased != 0 {
		t.Fatalf("a parked run was erased: %d, %v", erased, err)
	}
	if _, err := folder.Get(ctx, "run_1", Pending); err != nil {
		t.Fatal("the pending file did not survive a rewrite of the folder")
	}
	x.Runs = records{run: store.Run{ID: "run_1", Status: store.RunFailed}}
	for range 2 {
		if err := x.Moved(ctx, "run_1"); err != nil || erased != 1 {
			t.Fatalf("the ended run was erased %d times: %v", erased, err)
		}
	}
	x.EraseRun = func(string) error { return errBroken }
	_ = x.Hold(ctx, "run_1", "owner", time.Unix(0, 0))
	if err := x.Moved(ctx, "run_1"); !errors.Is(err, errBroken) {
		t.Fatalf("a record that could not be erased gave %v", err)
	}
	x.Folder = broken{Inside: folder, failGet: true}
	if err := x.Moved(ctx, "run_1"); !errors.Is(err, errBroken) {
		t.Fatalf("a pending file that could not be read gave %v", err)
	}
}

func TestAC8AFolderThatCannotBeErasedSaysSo(t *testing.T) {
	ctx := context.Background()
	runs := records{run: store.Run{ID: "run_1", Status: store.RunCompleted}}
	for name, folder := range map[string]broken{
		"list":   {Inside: NewInside(), failList: true},
		"remove": {Inside: NewInside(), failRemove: true},
	} {
		_ = folder.Put(ctx, "run_1", Notes, []byte("Ann"))
		if _, err := (Indexer{Folder: folder, Runs: runs}).Erase(ctx, "run_1"); !errors.Is(err, errBroken) {
			t.Errorf("a failed %s gave %v", name, err)
		}
	}
	if _, err := (Indexer{Folder: NewInside(), Runs: records{err: store.ErrNotFound}}).Erase(ctx, "run_1"); err == nil {
		t.Error("a record that could not be read gave no error")
	}
}

func TestAC30FinishPendingFinishesAWaitingErasureOfAnEndedRunAfterAMissedStatusChange(t *testing.T) {
	ctx := context.Background()
	folder := NewInside()
	erased := 0
	x := Indexer{
		Folder: folder, Runs: records{run: store.Run{ID: "run_1", Status: store.RunRunning}},
		EraseRun: func(string) error { erased++; return nil },
	}
	if err := x.Hold(ctx, "run_1", "owner", time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	if done, err := x.FinishPending(ctx, "run_1"); done || err != nil || erased != 0 {
		t.Fatalf("a running run's erasure finished: %v, %v", done, err)
	}
	x.Runs = records{run: store.Run{ID: "run_1", Status: store.RunCompleted}}
	if done, err := x.FinishPending(ctx, "run_1"); !done || err != nil || erased != 1 {
		t.Fatalf("the ended run's waiting erasure was not finished: %v, %v, %d", done, err, erased)
	}
	if _, err := folder.Get(ctx, "run_1", Pending); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the finished erasure is still waiting: %v", err)
	}
	x.Runs = records{err: store.ErrNotFound}
	if _, err := x.FinishPending(ctx, "run_1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a run that cannot be read gave %v", err)
	}
}

func TestAC10AFolderTheSweepEmptiedGetsItsIndexesOnlyWhenTheRunMovesAgain(t *testing.T) {
	ctx := context.Background()
	folder := NewInside()
	x := Indexer{Folder: folder, Runs: bigRun()}
	if err := x.Moved(ctx, "run_1"); err != nil {
		t.Fatal(err)
	}
	names, _ := folder.List(ctx, "run_1")
	for _, name := range names {
		_ = folder.Remove(ctx, "run_1", name)
	}
	_ = folder.Put(ctx, "run_1", Swept, []byte(`{}`))
	if err := x.Moved(ctx, "run_1"); err != nil {
		t.Fatal(err)
	}
	names, _ = folder.List(ctx, "run_1")
	for _, name := range names {
		if !strings.HasSuffix(name, "INDEX.md") && name != Swept {
			t.Errorf("a working file the sweep removed was written again: %s", name)
		}
	}
	x.Folder = broken{Inside: folder, failGet: true}
	if err := x.Moved(ctx, "run_1"); !errors.Is(err, errBroken) {
		t.Fatalf("a mark that could not be read gave %v", err)
	}
}
