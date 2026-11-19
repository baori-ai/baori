package main

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/desktable"
)

// FR-17: guard serve opens the front desk with the store, its table on the embedded file and a desk in this process
// on --store memory, and each run write leaves the run's status card on it.
func TestFR17TheGuardOpensTheFrontDeskWithTheStore(t *testing.T) {
	inProject(t, "storage/\n")
	for _, path := range []string{embedded.DefaultPath, storeMemory} {
		s := servingOn(path)
		opened, err := startStore(context.Background(), &s)
		if err != nil {
			t.Fatalf("starting on %s: %v", path, err)
		}
		_, table := opened.desk.(*desktable.Table)
		_, inside := opened.desk.(*frontdesk.Inside)
		if table != (path != storeMemory) || inside != (path == storeMemory) {
			t.Fatalf("on %s the desk is %T", path, opened.desk)
		}
		runs := storeOf(s)
		if err := runs.CreateRun(store.Run{ID: "r1", Status: store.RunRunning}); err != nil {
			t.Fatal(err)
		}
		reader, _ := runs.(interface {
			RunStatus(runID string) (string, bool)
		})
		if status, found := reader.RunStatus("r1"); !found || status != store.RunRunning {
			t.Fatalf("on %s the card reads %q %v", path, status, found)
		}
		_ = opened.Close()
	}
	if nowOf(serving{})().IsZero() {
		t.Fatal("a guard told no clock reads no time")
	}
}
