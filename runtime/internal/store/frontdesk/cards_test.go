package frontdesk_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func cardsOn(desk frontdesk.Desk, logs *bytes.Buffer) *frontdesk.Cards {
	return &frontdesk.Cards{
		Desk: desk, Tenant: "t1", Now: time.Now, Logger: slog.New(slog.NewTextHandler(logs, nil)),
	}
}

func noteOn(t *testing.T, desk frontdesk.Desk, key frontdesk.Key, value string) {
	t.Helper()
	item := frontdesk.Item{Key: key, Value: []byte(value), ExpiresAt: time.Now().Add(time.Hour)}
	if _, err := desk.Put(context.Background(), frontdesk.Put{Item: item}); err != nil {
		t.Fatal(err)
	}
}

// AC-4: a card that disagrees with the run database loses: the run database still holds its own status.
func TestAC4ACardThatDisagreesLosesToTheRunDatabase(t *testing.T) {
	desk := frontdesk.NewInside(time.Now)
	cards := cardsOn(desk, &bytes.Buffer{})
	runs := cards.Wrap(memory.New())
	if err := runs.CreateRun(store.Run{ID: "r1", Status: store.RunWaiting}); err != nil {
		t.Fatal(err)
	}
	noteOn(t, desk, cards.CardKey("r1"), `{"runId":"r1","status":"completed"}`)
	if status, found := cards.Status("r1"); !found || status != store.RunCompleted {
		t.Fatalf("the planted card reads %q %v", status, found)
	}
	if held, _, _ := runs.LoadRun("r1"); held.Status != store.RunWaiting {
		t.Fatalf("the run database reads %q, want waiting to win", held.Status)
	}
	noteOn(t, desk, cards.CardKey("r1"), `{"runId":"r2","status":"completed"}`)
	if _, found := cards.Status("r1"); found {
		t.Fatal("a card naming another run was read")
	}
}

// AC-4: a note moved into the run database is removed from the desk once the move is done, and stays when it fails.
func TestAC4AMovedNoteLeavesTheDeskOnlyOnceItIsKept(t *testing.T) {
	ctx := context.Background()
	desk := frontdesk.NewInside(time.Now)
	note := frontdesk.Key{Tenant: "t1", Kind: frontdesk.TicketCheck, Name: "r1/verify/1"}
	noteOn(t, desk, note, `1`)
	var kept []byte
	moved, err := frontdesk.MoveIn(ctx, desk, note, func(item frontdesk.Item) error { kept = item.Value; return nil })
	if _, left, _ := desk.Get(ctx, note); !moved || err != nil || left || string(kept) != `1` {
		t.Fatalf("the move gave %v %v, kept %s, and the note is left: %v", moved, err, kept, left)
	}
	if moved, err := frontdesk.MoveIn(ctx, desk, note, nil); moved || err != nil {
		t.Fatalf("moving a gone note gave %v %v", moved, err)
	}
	noteOn(t, desk, note, `2`)
	refused := errors.New("the run database is down")
	_, err = frontdesk.MoveIn(ctx, desk, note, func(frontdesk.Item) error { return refused })
	if _, left, _ := desk.Get(ctx, note); !errors.Is(err, refused) || !left {
		t.Fatalf("a failed keep gave %v and left the note: %v", err, left)
	}
}

// AC-14: erasing a run removes its status card and its approval copy from the desk.
func TestAC14ErasureRemovesTheStatusCardAndTheApprovalCopy(t *testing.T) {
	ctx := context.Background()
	desk := frontdesk.NewInside(time.Now)
	cards := cardsOn(desk, &bytes.Buffer{})
	runs := cards.Wrap(memory.New())
	_ = runs.CreateRun(store.Run{ID: "r1", Status: store.RunWaiting, Input: map[string]any{"email": "ann@example.com"}})
	_, _ = desk.Put(ctx, frontdesk.Put{Item: frontdesk.Item{
		Key: cards.CopyKey("r1"), Value: []byte(`{"for":"ann@example.com"}`), ExpiresAt: time.Now().Add(time.Hour),
	}})
	if err := runs.EraseContent("r1"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []frontdesk.Key{cards.CardKey("r1"), cards.CopyKey("r1")} {
		if _, found, _ := desk.Get(ctx, key); found {
			t.Fatalf("the %s is still on the desk after erasure", key.Kind)
		}
	}
}

// broken is a desk that cannot be reached.
type broken struct{}

func (broken) Put(context.Context, frontdesk.Put) (frontdesk.Outcome, error) {
	return "", frontdesk.ErrUnreachable
}

func (broken) Get(context.Context, frontdesk.Key) (frontdesk.Item, bool, error) {
	return frontdesk.Item{}, false, frontdesk.ErrUnreachable
}
func (broken) Delete(context.Context, frontdesk.Key) error { return frontdesk.ErrUnreachable }
func (broken) Swap(context.Context, frontdesk.Key, frontdesk.Match, *frontdesk.Item) (bool, error) {
	return false, frontdesk.ErrUnreachable
}

func (broken) Increment(context.Context, frontdesk.Key, int64, time.Time) (int64, error) {
	return 0, frontdesk.ErrUnreachable
}

// AC-12: a card the desk cannot take is logged and the run goes on; nil cards keep the store as it is.
func TestAC12ACardTheDeskCannotTakeIsLoggedAndTheRunGoesOn(t *testing.T) {
	logs := &bytes.Buffer{}
	cards := cardsOn(broken{}, logs)
	runs := cards.Wrap(memory.New())
	run := store.Run{ID: "r1", Status: store.RunRunning}
	if err := errors.Join(runs.CreateRun(run), runs.UpdateRun(run), runs.EraseContent("r1")); err != nil {
		t.Fatalf("a run write failed on a broken desk: %v", err)
	}
	if !strings.Contains(logs.String(), "run status card") || !strings.Contains(logs.String(), "erasing") {
		t.Fatalf("the logs hold %q", logs.String())
	}
	if _, found := cards.Status("r1"); found {
		t.Fatal("a broken desk gave a card")
	}
	var none *frontdesk.Cards
	plain := memory.New()
	if none.Wrap(plain) != plain {
		t.Fatal("nil cards wrapped the store")
	}
	if _, found := none.Status("r1"); found {
		t.Fatal("nil cards gave a card")
	}
	failing := cardsOn(frontdesk.NewInside(time.Now), logs).Wrap(memory.New())
	if errors.Join(failing.UpdateRun(run), failing.EraseContent("missing")) == nil {
		t.Fatal("a failed run database write was not reported")
	}
	_ = failing.CreateRun(run)
	if failing.CreateRun(run) == nil {
		t.Fatal("a second create of one run was not refused")
	}
}
