package branchrun

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/fence"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

type focusKey struct{}

type watchKey struct{}

// Focus is what a branch invocation drives: one branch of one group, whether the drive reached it, and whether the
// branch split for time there, so it is started again in a new invocation.
type Focus struct {
	Group   string
	Index   int
	Reached bool
	Again   bool
}

// Watch reads, at each child boundary under a group whose branches run in their own invocations, whether a sibling
// ended the group: one whose saved end is stopped, or a failure no optional, fallback or continue carries. It raises
// the group's fence for it, so no write under the branch starts after.
type Watch struct {
	store Store
	run   string
	group string
	steps []plan.Step
	fence *fence.Fence
}

// Focused gives a context that drives only the focused branch of its group.
func Focused(ctx context.Context, focused *Focus) context.Context {
	return context.WithValue(ctx, focusKey{}, focused)
}

// FocusOf gives the branch a context drives alone, nil for none.
func FocusOf(ctx context.Context) *Focus {
	found, _ := ctx.Value(focusKey{}).(*Focus)
	return found
}

// watched gives a context whose child boundaries stop once a sibling of the group ended it.
func watched(ctx context.Context, h Entered, f *fence.Fence) context.Context {
	g := groupOf(h)
	w := &Watch{store: h.Arms().Store, run: h.Record().ID, group: g.path, steps: g.step.Steps, fence: f}
	return context.WithValue(ctx, watchKey{}, w)
}

// WatchOf gives the watch of the group a context runs under, nil for none.
func WatchOf(ctx context.Context) *Watch {
	found, _ := ctx.Value(watchKey{}).(*Watch)
	return found
}

// Stopped tells whether a sibling ended the group the context runs under, with an error when that cannot be read.
func Stopped(ctx context.Context) (bool, error) {
	w := WatchOf(ctx)
	if w == nil {
		return false, nil
	}
	return w.Ended()
}

// Ended tells whether a sibling ended the group, raising the group's fence when one did. A sibling whose end cannot be
// read may have ended it, so with none known to have done so that is an error, and the caller starts nothing more.
func (w *Watch) Ended() (bool, error) {
	var unread error
	for i := range w.steps {
		s := &w.steps[i]
		res, err := w.store.Step(w.run, plan.Join(w.group, s.ID))
		if err == nil && EndsGroup(s, res) {
			w.fence.Raise(s.ID)
			return true, nil
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			unread = unreadEnd(plan.Join(w.group, s.ID), err)
		}
	}
	return false, unread
}

// unreadEnd says that the saved end of a branch could not be read.
func unreadEnd(path string, err error) error {
	return fmt.Errorf("reading the end of branch %s: %w", path, err)
}
