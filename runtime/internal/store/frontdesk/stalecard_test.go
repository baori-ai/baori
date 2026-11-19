package frontdesk_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// refusingPuts is a desk that takes reads and deletes but refuses every put once told to.
type refusingPuts struct {
	frontdesk.Desk
	refuse bool
}

func (d *refusingPuts) Put(ctx context.Context, put frontdesk.Put) (frontdesk.Outcome, error) {
	if d.refuse {
		return "", frontdesk.ErrUnreachable
	}
	return d.Desk.Put(ctx, put)
}

// AC-12: a status card that could not be written is removed, so a reader falls back to the run database at once
// rather than read the old status until the card expires.
func TestAC12ACardThatCouldNotBeWrittenIsRemovedSoReadersFallBackToTheRunDatabase(t *testing.T) {
	desk := &refusingPuts{Desk: frontdesk.NewInside(time.Now)}
	logs := &bytes.Buffer{}
	cards := cardsOn(desk, logs)
	runs := cards.Wrap(memory.New())
	run := store.Run{ID: "r1", Status: store.RunRunning}
	if err := runs.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	if status, found := cards.Status("r1"); !found || status != store.RunRunning {
		t.Fatalf("the first card reads %q %v", status, found)
	}
	desk.refuse = true
	run.Status = store.RunWaiting
	if err := runs.UpdateRun(run); err != nil {
		t.Fatalf("a card the desk refused stopped the run: %v", err)
	}
	if status, found := cards.Status("r1"); found {
		t.Fatalf("a stale card still reads %q after its write failed", status)
	}
	if !bytes.Contains(logs.Bytes(), []byte("writing the run status card")) {
		t.Errorf("the failed write was not logged: %s", logs.String())
	}
}
