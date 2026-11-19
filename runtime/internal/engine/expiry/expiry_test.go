package expiry_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/expiry"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	runID = "run_1"
	aprID = "apr_1"
)

var errBroken = errors.New("broken")

type approvals struct {
	pending  []store.Approval
	listErr  error
	expired  bool
	expErr   error
	marked   []string
	nudgeErr error
}

func (a *approvals) PendingApprovals() ([]store.Approval, error) { return a.pending, a.listErr }

func (a *approvals) LoadRun(string) (store.Run, []store.StepResult, error) {
	return store.Run{Status: store.RunWaiting}, nil, nil
}

func (a *approvals) ExpireApproval(id string, _ time.Time) (store.Approval, bool, error) {
	return store.Approval{ID: id, RunID: runID, Path: "ok"}, a.expired, a.expErr
}

func (a *approvals) NudgeApproval(id string, _ time.Time) (store.Approval, []string, error) {
	return store.Approval{ID: id, RunID: runID, Path: "ok"}, a.marked, a.nudgeErr
}

// sleeps is a clock whose Sleep returns nil the given number of times, then stops.
type sleeps struct{ left int }

func (s *sleeps) Now() time.Time { return time.Unix(0, 0) }

func (s *sleeps) Sleep(context.Context, time.Duration) error {
	if s.left == 0 {
		return context.Canceled
	}
	s.left--
	return nil
}

type bench struct {
	settler expiry.Settler
	logs    *bytes.Buffer
	mu      sync.Mutex
	written []listening.Handed
	resumed []string
	spawned []func(context.Context)
}

func newBench(s *approvals, sleepsLeft int, writeErr error) *bench {
	b := &bench{logs: &bytes.Buffer{}}
	b.settler = expiry.Settler{
		Store: s, Board: &listening.Board{}, Runs: runlock.New(func(f func()) { f() }), Clock: &sleeps{left: sleepsLeft},
		Logger: slog.New(slog.NewTextHandler(b.logs, nil)),
		Write: func(h listening.Handed) error {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.written = append(b.written, h)
			return writeErr
		},
		Resume: func(id string) { b.resumed = append(b.resumed, id) },
		Spawn:  func(f func(context.Context)) { b.spawned = append(b.spawned, f) },
	}
	return b
}

func TestAC44TheSweepNudgesAndExpiresWhatIsDueUnderAFreeLockAndResumesTheRun(t *testing.T) {
	s := &approvals{pending: []store.Approval{{ID: aprID, RunID: runID}}, expired: true, marked: []string{"remind"}}
	b := newBench(s, 0, nil)
	err := b.settler.Due(time.Unix(0, 0), func() []error { return []error{errBroken} })
	if !errors.Is(err, errBroken) {
		t.Fatalf("the rest of the sweep failed and gave %v", err)
	}
	if len(b.written) != 2 || b.written[0].Nudge != "remind" || b.written[1].Nudge != "" {
		t.Fatalf("written %+v", b.written)
	}
	if len(b.resumed) != 1 || b.resumed[0] != runID {
		t.Fatalf("resumed %v, want the run once, after its expiry", b.resumed)
	}
	s.listErr = errBroken
	if err := b.settler.Due(time.Unix(0, 0), nil); err == nil || !strings.Contains(err.Error(), "listing the approvals") {
		t.Fatalf("a store that cannot list gave %v", err)
	}
}

func TestAC44AStoreThatFailsOrMovesNothingIsSaidOrLeft(t *testing.T) {
	s := &approvals{pending: []store.Approval{{ID: aprID, RunID: runID}}, expErr: errBroken, nudgeErr: errBroken}
	b := newBench(s, 0, nil)
	err := b.settler.Due(time.Unix(0, 0), func() []error { return nil })
	if err == nil || !strings.Contains(err.Error(), "expiring an approval") || !strings.Contains(err.Error(), "nudging") {
		t.Fatalf("a failing store gave %v", err)
	}
	refusal := errors.New("too late")
	if got := b.settler.RefuseLate(aprID, time.Unix(0, 0), refusal); !errors.Is(got, refusal) {
		t.Fatalf("a late answer gave %v", got)
	}
	if !strings.Contains(b.logs.String(), "a late answer could not stop its run") {
		t.Fatalf("logs %s", b.logs.String())
	}
	quiet := newBench(&approvals{}, 0, nil)
	if got := quiet.settler.RefuseLate(aprID, time.Unix(0, 0), refusal); !errors.Is(got, refusal) ||
		len(quiet.written) != 0 {
		t.Fatalf("an approval not moved gave %v and wrote %+v", got, quiet.written)
	}
}

func TestAC44ABusyRunIsHandedToItsListeningDriveOrRetriedEachSecond(t *testing.T) {
	s := &approvals{expired: true}
	b := newBench(s, 1, errBroken)
	unlock := b.settler.Runs.Lock(runID)
	l := b.settler.Board.Listen(runID, "ok")
	_ = b.settler.RefuseLate(aprID, time.Unix(0, 0), nil)
	if h := <-l.Handed; h.Approval.ID != aprID || len(b.spawned) != 0 {
		t.Fatalf("handed %+v spawned %d", h, len(b.spawned))
	}
	b.settler.Board.Unlisten(l)
	_ = b.settler.RefuseLate("apr_2", time.Unix(0, 0), nil)
	if len(b.spawned) != 1 {
		t.Fatalf("a busy run with no listener must be retried, spawned %d", len(b.spawned))
	}
	unlock()
	b.spawned[0](t.Context())
	if len(b.written) != 1 || !strings.Contains(b.logs.String(), "an expiry or a nudge could not be written") {
		t.Fatalf("written %+v logs %s", b.written, b.logs.String())
	}
}

func TestAC44ARetryWritesOnShutdownOrHandsOffToADriveThatStartedListening(t *testing.T) {
	b := newBench(&approvals{expired: true}, 0, nil)
	unlock := b.settler.Runs.Lock(runID)
	_ = b.settler.RefuseLate(aprID, time.Unix(0, 0), nil)
	unlock()
	b.spawned[0](t.Context())
	if len(b.written) != 1 {
		t.Fatalf("a retry on shutdown must write under the lock, wrote %+v", b.written)
	}
	handed := newBench(&approvals{expired: true}, 1, nil)
	held := handed.settler.Runs.Lock(runID)
	defer held()
	_ = handed.settler.RefuseLate(aprID, time.Unix(0, 0), nil)
	l := handed.settler.Board.Listen(runID, "ok")
	handed.spawned[0](t.Context())
	if h := <-l.Handed; h.Approval.ID != aprID || len(handed.written) != 0 {
		t.Fatalf("handed %+v written %+v", h, handed.written)
	}
}

func TestAC44TheWatchSweepsEachSecondAndLogsASweepThatFailed(t *testing.T) {
	b := newBench(&approvals{}, 2, nil)
	sweeps := 0
	b.settler.Watch(t.Context(), func() error {
		sweeps++
		return errBroken
	})
	if sweeps != 2 || !strings.Contains(b.logs.String(), "the expiry sweep failed") {
		t.Fatalf("sweeps %d logs %s", sweeps, b.logs.String())
	}
}
