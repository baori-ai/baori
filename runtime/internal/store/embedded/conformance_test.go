package embedded_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/claims"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/controls"
	deskconformance "github.com/baori-ai/baori/runtime/internal/store/conformance/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/loops"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/looptable"
)

// AC-1: the store conformance suite passes on the embedded store.
func TestAC1StoreConformanceOnTheEmbeddedStore(t *testing.T) {
	conformance.Store(t, conformance.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			return open(t, pathIn(t))
		},
		Reopen: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(*embedded.Store)
			if err := held.Close(); err != nil {
				t.Fatalf("closing: %v", err)
			}
			return open(t, held.Path())
		},
		Crash: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(*embedded.Store)
			held.Abandon()
			return open(t, held.Path())
		},
	})
}

func TestAC62SignInConformanceOnTheEmbeddedStore(t *testing.T) {
	conformance.SignIns(t, conformance.SignInHarness{
		Fresh: func(t *testing.T) store.SignIns {
			t.Helper()
			made := open(t, pathIn(t))
			t.Cleanup(func() { _ = made.Close() })
			return made
		},
		Reopen: func(t *testing.T, s store.SignIns) store.SignIns {
			t.Helper()
			held, _ := s.(*embedded.Store)
			if err := held.Close(); err != nil {
				t.Fatalf("closing: %v", err)
			}
			return open(t, held.Path())
		},
	})
}

func TestAC121ClaimsConformanceOnTheEmbeddedStore(t *testing.T) {
	claims.Run(t, claims.Harness{Fresh: func(t *testing.T) store.Store {
		t.Helper()
		made := open(t, pathIn(t))
		t.Cleanup(func() { _ = made.Close() })
		return made
	}})
}

// AC-26: the controls conformance suite passes on the embedded store.
func TestAC26ControlsConformanceOnTheEmbeddedStore(t *testing.T) {
	controls.Run(t, controls.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			made := open(t, pathIn(t))
			t.Cleanup(func() { _ = made.Close() })
			return made
		},
		StepDown: func(ctx context.Context, s store.Store) error {
			held, _ := s.(*embedded.Store)
			for range held.Current() - 10 {
				if err := held.StepDown(ctx); err != nil {
					return err
				}
			}
			return held.StepDown(ctx)
		},
	})
}

// AC-1: the front desk conformance suite passes on the embedded store.
func TestAC1FrontDeskConformanceOnTheEmbeddedStore(t *testing.T) {
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(t *testing.T, now func() time.Time) frontdesk.Desk {
		t.Helper()
		made := open(t, pathIn(t))
		t.Cleanup(func() { _ = made.Close() })
		return made.FrontDesk(now)
	}})
}

// AC-6: version 11 steps down with no refusal guard, even with items on the desk, and version 10 data survives.
func TestAC6Version11StepsDownFreelyAndVersion10DataSurvives(t *testing.T) {
	ctx := context.Background()
	s := open(t, pathIn(t))
	defer func() { _ = s.Close() }()
	if err := s.CreateRun(store.Run{ID: "run_kept", Agent: refundAgent, Status: store.RunWaiting}); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC) }
	k := frontdesk.Key{Tenant: "t1", Kind: frontdesk.StatusCard, Name: "run_kept"}
	if _, err := s.FrontDesk(now).Put(ctx, frontdesk.Put{Item: frontdesk.Item{
		Key: k, Value: []byte(`{"status":"waiting"}`), ExpiresAt: now().Add(time.Hour),
	}}); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := s.StepDown(ctx); err != nil {
			t.Fatalf("the step down of versions 14, 13, 12 and 11 gave %v", err)
		}
	}
	if found, _ := s.Version(ctx); found != 10 {
		t.Fatalf("the store is at %d, want 10", found)
	}
	if run, _, err := s.LoadRun("run_kept"); err != nil || run.Status != store.RunWaiting {
		t.Fatalf("the version 10 run did not survive: %+v %v", run, err)
	}
	if _, _, err := s.FrontDesk(now).Get(ctx, k); err == nil {
		t.Fatal("the front desk table is still there")
	}
}

// AC-1 AC-2 AC-33: the checkpoint suite passes on the embedded store.
func TestAC1AC2AC33CheckpointConformanceOnTheEmbeddedStore(t *testing.T) {
	loops.Run(t, loops.Harness{Fresh: func(t *testing.T) checkpoints.Book {
		t.Helper()
		made := open(t, pathIn(t))
		t.Cleanup(func() { _ = made.Close() })
		return made.Checkpoints()
	}})
}

// AC-1: version 12 steps down only when no running run holds a checkpoint, the only copy of its progress.
func TestAC1Version12StepsDownOnlyWhenNoRunningRunHoldsACheckpoint(t *testing.T) {
	ctx := context.Background()
	s := open(t, pathIn(t))
	defer func() { _ = s.Close() }()
	const longRun = "run_long"
	if err := s.CreateRun(store.Run{ID: longRun, Agent: refundAgent, Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	cp := checkpoints.Checkpoint{Run: longRun, Loop: "orders", Count: 500, Status: checkpoints.Running}
	if err := s.Checkpoints().Save(ctx, cp, nil); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.StepDown(ctx); err != nil {
			t.Fatalf("the step down of the empty learning and console versions gave %v", err)
		}
	}
	if err := s.StepDown(ctx); !errors.Is(err, looptable.ErrHoldsProgress) {
		t.Fatalf("the step down over a running run's checkpoint gave %v", err)
	}
	if err := s.UpdateRun(store.Run{ID: longRun, Agent: refundAgent, Status: store.RunCompleted}); err != nil {
		t.Fatal(err)
	}
	if err := s.StepDown(ctx); err != nil {
		t.Fatalf("the step down after the run finished gave %v", err)
	}
	if found, _ := s.Version(ctx); found != 11 {
		t.Fatalf("the store is at %d, want 11", found)
	}
}
