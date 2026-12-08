package rotation_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// brokenDriver is a memory driver whose chosen call fails, from its nth time on.
type brokenDriver struct {
	wire.Driver
	fail string
	from int
	mu   sync.Mutex
	seen int
}

func (b *brokenDriver) err(call string) error {
	if b.fail != call {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seen++
	if b.seen < b.from {
		return nil
	}
	return errDown
}

func (b *brokenDriver) Get(ctx context.Context, key wire.Key) (wire.Record, bool, error) {
	if err := b.err("Get"); err != nil {
		return wire.Record{}, false, err
	}
	return b.Driver.Get(ctx, key)
}

func (b *brokenDriver) PutIfVersion(ctx context.Context, put wire.Put) (wire.PutResult, error) {
	if err := b.err("PutIfVersion"); err != nil {
		return wire.PutResult{}, err
	}
	return b.Driver.PutIfVersion(ctx, put)
}

func (b *brokenDriver) ScanRelock(ctx context.Context, scan wire.RelockScan) (wire.RelockPage, error) {
	if err := b.err("ScanRelock"); err != nil {
		return wire.RelockPage{}, err
	}
	return b.Driver.ScanRelock(ctx, scan)
}

func (b *brokenDriver) ListSubject(ctx context.Context, subject wire.Subject) ([]wire.Record, error) {
	if err := b.err("ListSubject"); err != nil {
		return nil, err
	}
	return b.Driver.ListSubject(ctx, subject)
}

func (b *brokenDriver) DeleteSubject(ctx context.Context, subject wire.Subject) (int, error) {
	if err := b.err("DeleteSubject"); err != nil {
		return 0, err
	}
	return b.Driver.DeleteSubject(ctx, subject)
}

func TestAC46ASweepThatCannotReadSaveOrPageStopsAndLosesNothing(t *testing.T) {
	for _, tc := range []struct{ call string }{
		{"Get"}, {"PutIfVersion"}, {"ScanRelock"},
	} {
		for from := 1; from <= 6; from++ {
			t.Run(fmt.Sprintf("%s from %d", tc.call, from), func(t *testing.T) {
				back := fake.New()
				w := newWorld(t, back, 13)
				broken := &brokenDriver{Driver: back, fail: tc.call, from: from}
				if _, err := sweepAt(w, broken, nil).Run(context.Background()); (err == nil) != (broken.seen < from) {
					t.Fatalf("the sweep met %d calls of %s and answered %v", broken.seen, tc.call, err)
				}
				result, err := sweepAt(w, back, nil).Run(context.Background())
				if err != nil || result.Resealed != 13 {
					t.Fatalf("after the failure: %+v (%v)", result, err)
				}
				w.everyValueIsUnderTheNewKey(t, back)
			})
		}
	}
}

func TestAC46TheSweepRefusesADamagedProgressRecordAndAValueThatDoesNotOpen(t *testing.T) {
	ctx := context.Background()
	back := fake.New()
	w := newWorld(t, back, 1)
	if _, err := back.PutIfVersion(ctx, wire.Put{Key: rotation.ProgressKey(), Body: wire.Body{
		Fields: map[string]any{"progress": "not an object"},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sweepAt(w, back, nil).Run(ctx); err == nil {
		t.Fatal("a damaged progress record was read")
	}
	if _, err := rotation.FinalPass(ctx, back, targets(), start()); err == nil {
		t.Fatal("the final pass read a damaged progress record")
	}
	other := fake.New()
	stray := newWorld(t, other, 2)
	record, _, _ := other.Get(ctx, stray.keys[0])
	record.Body.Fields[field] = sealAt(t, w.ring, start().Add(day), record.Key, field, "x")
	if _, err := other.PutIfVersion(ctx, wire.Put{Key: record.Key, Expected: 1, Body: record.Body}); err != nil {
		t.Fatal(err)
	}
	if _, err := sweepAt(stray, other, nil).Run(ctx); err == nil || !strings.Contains(err.Error(), "s1:day-zero") {
		t.Fatalf("a value under a key the store does not hold: %v, want a refusal naming its key id", err)
	}
	if _, err := rotation.Rekey(ctx, other, stray.ring, start(), record, "elsewhere"); err == nil {
		t.Fatal("a value that does not open was re-keyed")
	}
	none := &world{seeded: &seeded{store: keystore.Open(keystore.Memory())}}
	none.ring = keystore.Ring(none.store, keystore.PurposeMemorySeal)
	if _, err := sweepAt(none, fake.New(), nil).Run(ctx); err == nil {
		t.Fatal("a sweep with no memory key ran")
	}
}

func TestAC46TwoSweepsNeverBothAdvanceOneCursor(t *testing.T) {
	ctx := context.Background()
	back := fake.New()
	w := newWorld(t, back, 13)
	racing := &racer{Driver: back}
	if _, err := sweepAt(w, racing, nil).Run(ctx); !errors.Is(err, rotation.ErrProgressMoved) {
		t.Fatalf("got %v, want the second sweep to find the progress moved", err)
	}
	if result, err := sweepAt(w, back, nil).Run(ctx); err != nil || result.Resealed != 13 {
		t.Fatalf("after the race: %+v (%v)", result, err)
	}
}

// racer saves another sweep's progress just before this one first saves.
type racer struct {
	wire.Driver
	once sync.Once
}

func (r *racer) PutIfVersion(ctx context.Context, put wire.Put) (wire.PutResult, error) {
	if put.Key == rotation.ProgressKey() {
		r.once.Do(func() { _, _ = r.Driver.PutIfVersion(ctx, put) })
	}
	return r.Driver.PutIfVersion(ctx, put)
}

func TestAC46TheSweepPausesBetweenPagesAndStopsWhenItsContextEnds(t *testing.T) {
	back := fake.New()
	w := newWorld(t, back, 13)
	s := sweepAt(w, back, nil)
	s.Sleep, s.Pause, s.Batch = nil, time.Millisecond, 5000
	if result, err := s.Run(context.Background()); err != nil || result.Resealed != 13 {
		t.Fatalf("a sweep with a large batch: %+v (%v)", result, err)
	}
	again := newWorld(t, fake.New(), 13)
	stopped := sweepAt(again, again.driver, nil)
	stopped.Sleep, stopped.Batch, stopped.Pause = nil, 0, 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := stopped.Run(ctx); err != nil {
		t.Fatalf("a sweep of one page per target never pauses: %v", err)
	}
	small := sweepAt(again, again.driver, nil)
	small.Sleep, small.Batch = nil, 1
	small.Ring = keystore.Ring(again.store, keystore.PurposeMemorySeal)
	if _, err := small.Run(ctx); err != nil {
		t.Fatalf("a finished sweep has nothing to page: %v", err)
	}
	fresh := newWorld(t, fake.New(), 13)
	paused := sweepAt(fresh, fresh.driver, nil)
	paused.Sleep, paused.Batch = nil, 2
	if _, err := paused.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled sweep: %v", err)
	}
}
