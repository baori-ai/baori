package branchrun

import (
	"context"
	"errors"
	"fmt"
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

// arm claims a branch's arming once, arms its keyed check and starts its wake, and says whether the branch is away. One
// armed before is away unless it was kept in the group's own invocation, as one whose wake could not be started is; its
// wake is started again when the invocation that armed it never got to that. A claim that cannot be read is an error:
// the branch may be away, so it runs nowhere here.
func (a Arms) arm(ctx context.Context, key wakes.BranchKey, holder string) (bool, error) {
	first, err := a.Store.ClaimUnique(claimArmed, claimKey(key), holder)
	if err != nil {
		return false, unreadClaim(key, err)
	}
	if first {
		return a.start(ctx, key), nil
	}
	kept, err := a.inParent(key)
	if err != nil || kept {
		return false, err
	}
	never, err := a.Store.ClaimUnique(claimStarted, claimKey(key), holderAgain)
	if err != nil {
		return false, unreadClaim(key, err)
	}
	return !never || a.start(ctx, key), nil
}

// start arms the branch's check, starts its wake and marks that done, and says whether the branch is away. A wake
// started twice does no harm, as one invocation at a time holds the branch's lease, so a mark that could not be made
// only starts it again.
func (a Arms) start(ctx context.Context, key wakes.BranchKey) bool {
	a.check(ctx, key)
	if a.invoke(ctx, key) != nil {
		return !a.keepInParent(ctx, key)
	}
	_, _ = a.Store.ClaimUnique(claimStarted, claimKey(key), holderStarted)
	return true
}

// unreadClaim says that a claim of a branch could not be read.
func unreadClaim(key wakes.BranchKey, err error) error {
	return fmt.Errorf("reading the claim of branch %d of group %s: %w", key.Branch, key.Group, err)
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

// inParent tells whether a branch was marked as one the group's own invocation runs, with an error when that cannot be
// read, as then nobody knows who runs it.
func (a Arms) inParent(key wakes.BranchKey) (bool, error) {
	away, err := a.Store.ClaimUnique(claimInParent, claimKey(key), holderAway)
	if err != nil {
		return false, unreadClaim(key, err)
	}
	return !away, nil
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

// later leaves a branch that could not be read to its check, armed again; with no failure there is nothing to do.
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

// errLeaseLost is why a branch's drive was cancelled: its lease may be another invocation's now.
var errLeaseLost = errors.New("the branch's lease was lost to another invocation")

// Lost tells whether the drive of a context lost its branch's lease. What the cancel then did to a step is no end of
// that step, so nothing of it is saved: the invocation that holds the lease runs it.
func Lost(ctx context.Context) bool {
	return errors.Is(context.Cause(ctx), errLeaseLost)
}

// take takes the branch's lease, renewed while it drives, and gives the drive's context, cancelled once the lease is
// lost, and what lets it go. False when another invocation holds it, and an error when nobody can say.
func (a Arms) take(ctx context.Context, name string) (context.Context, func(), bool, error) {
	holder := "branch_" + a.IDs.Hex(8)
	until, taken, err := a.lease(name, holder)
	if err != nil || !taken {
		return nil, nil, false, err
	}
	driving, lose := context.WithCancelCause(ctx)
	renewing, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if a.renew(renewing, name, holder, until) {
			lose(errLeaseLost)
		}
	}()
	return driving, func() {
		stop()
		<-done
		lose(nil)
		_, _ = a.Store.FreeLease(Lease, name, holder)
	}, true, nil
}

// renew keeps the lease until its context ends, and says whether it was lost instead: another invocation took it, or
// the store could not be reached until the last term was about to end.
func (a Arms) renew(ctx context.Context, name, holder string, until time.Time) bool {
	for a.Clock.Sleep(ctx, runlock.Renew) == nil {
		next, taken, err := a.lease(name, holder)
		switch {
		case taken:
			until = next
		case err == nil || !a.Clock.Now().Add(runlock.Renew).Before(until):
			return true
		}
	}
	return false
}

// lease takes or renews the lease for a term, and gives when that term ends.
func (a Arms) lease(name, holder string) (time.Time, bool, error) {
	now := a.Clock.Now()
	lease := store.Lease{Scope: Lease, Key: name, Holder: holder, Until: now.Add(runlock.Term)}
	_, taken, err := a.Store.TakeLease(lease, now)
	if err != nil {
		return lease.Until, false, fmt.Errorf("taking the lease of branch wake %s: %w", name, err)
	}
	return lease.Until, taken, nil
}
