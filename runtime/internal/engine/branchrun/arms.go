package branchrun

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Store is what the branches read and claim of the store.
type Store interface {
	ClaimUnique(tool string, key []string, opID string) (bool, error)
	Step(runID, path string) (store.StepResult, error)
	TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error)
	FreeLease(scope, key, holder string) (bool, error)
}

// Arms arms, claims and starts the branches of a run. Wakes arms each branch's keyed check and may be nil; Invoker
// starts a branch's wake and is nil where there is no invocation seam.
type Arms struct {
	Store   Store
	Wakes   wakes.Scheduler
	Invoker wakes.Invoker
	Clock   seams.Clock
	IDs     seams.IDs
	Logger  *slog.Logger
}

// claimKey is the key of a branch's claims: its run, group and place.
func claimKey(key wakes.BranchKey) []string {
	return []string{key.Run, key.Group, strconv.Itoa(key.Branch)}
}

// arm claims a branch's arming once, arms its keyed check and starts its wake; a branch armed before is away unless it
// was kept in the group's own invocation, as one whose wake could not be started is.
func (a Arms) arm(ctx context.Context, key wakes.BranchKey, holder string) bool {
	first, err := a.Store.ClaimUnique(claimArmed, claimKey(key), holder)
	if err != nil {
		a.warn(key, "a branch could not be claimed, so it runs in this invocation", err)
		return false
	}
	if !first {
		return !a.inParent(key)
	}
	a.check(ctx, key)
	return a.invoke(ctx, key) == nil || !a.keepInParent(ctx, key)
}

// keepInParent marks a branch whose wake could not be started as one the group's own invocation runs, so a group
// entered again, after a split for time, drives it there and no other invocation does, and cancels its check. False
// when the mark was not made: the store failed, or the branch's check read it first and drives it, so it stays away.
func (a Arms) keepInParent(ctx context.Context, key wakes.BranchKey) bool {
	kept, err := a.Store.ClaimUnique(claimInParent, claimKey(key), holderParent)
	if err != nil || !kept {
		a.warn(key, "a branch whose wake did not start stays away, where its check drives it", err)
		return false
	}
	if wake, err := wakes.ForBranch(key, a.Clock.Now()); err == nil && a.Wakes != nil {
		_ = a.Wakes.Cancel(ctx, wake)
	}
	return true
}

// inParent tells whether a branch was marked as one the group's own invocation runs. A store that cannot answer
// leaves it away, where its keyed check drives it.
func (a Arms) inParent(key wakes.BranchKey) bool {
	away, err := a.Store.ClaimUnique(claimInParent, claimKey(key), holderAway)
	return err == nil && !away
}

// check arms the branch's keyed check CheckAfter from now through the wake scheduler, by the branch wake's own name,
// so arming it again moves it and never adds a second. Without a scheduler nothing is armed.
func (a Arms) check(ctx context.Context, key wakes.BranchKey) {
	if a.Wakes == nil {
		return
	}
	wake, err := wakes.ForBranch(key, a.Clock.Now().Add(CheckAfter))
	if err == nil {
		err = a.Wakes.Once(ctx, wake)
	}
	if err != nil {
		a.warn(key, "a branch's check could not be armed", err)
	}
}

// later leaves a branch whose end could not be read to its check, armed again; with no failure there is nothing to do.
func (a Arms) later(ctx context.Context, key wakes.BranchKey, unread error) error {
	if unread != nil {
		a.check(ctx, key)
	}
	return unread
}

// invoke starts one branch's wake through the invocation seam.
func (a Arms) invoke(ctx context.Context, key wakes.BranchKey) error {
	wake, err := wakes.ForBranch(key, a.Clock.Now())
	if err == nil {
		err = a.Invoker.Invoke(ctx, wake)
	}
	if err != nil {
		a.warn(key, "a branch wake could not be started, so the branch runs in this invocation", err)
	}
	return err
}

func (a Arms) warn(key wakes.BranchKey, message string, err error) {
	a.Logger.Warn(message, slog.String("runId", key.Run), slog.String("group", key.Group),
		slog.Int("branch", key.Branch), slog.Any("error", err))
}

// take takes the branch's lease, renewed while it drives, and gives the drive's context, cancelled once the lease is
// lost, and what lets it go. False when another invocation holds it.
func (a Arms) take(ctx context.Context, name string) (context.Context, func(), bool) {
	holder := "branch_" + a.IDs.Hex(8)
	if !a.lease(name, holder) {
		return nil, nil, false
	}
	driving, lose := context.WithCancel(ctx)
	renewing, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for a.Clock.Sleep(renewing, runlock.Renew) == nil {
			if !a.lease(name, holder) {
				lose()
				return
			}
		}
	}()
	return driving, func() {
		stop()
		<-done
		lose()
		_, _ = a.Store.FreeLease(Lease, name, holder)
	}, true
}

func (a Arms) lease(name, holder string) bool {
	now := a.Clock.Now()
	lease := store.Lease{Scope: Lease, Key: name, Holder: holder, Until: now.Add(runlock.Term)}
	_, taken, err := a.Store.TakeLease(lease, now)
	return err == nil && taken
}
