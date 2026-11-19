package loops_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/loops"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func TestAC1AC2TheBookInThisProcessPassesTheCheckpointSuite(t *testing.T) {
	loops.Run(t, loops.Harness{Fresh: func(*testing.T) checkpoints.Book { return checkpoints.NewInside() }})
}

var errBroken = errors.New("broken")

// broken fails every call.
type broken struct{ *checkpoints.Inside }

func (broken) Save(context.Context, checkpoints.Checkpoint, []checkpoints.Item) error {
	return errBroken
}

func (broken) Checkpoint(context.Context, string, string) (checkpoints.Checkpoint, bool, error) {
	return checkpoints.Checkpoint{}, false, errBroken
}

func (broken) Items(context.Context, string, string) ([]checkpoints.Item, error) {
	return nil, errBroken
}

func (broken) Forget(context.Context, string) error { return errBroken }

// doubling appends a repeated key instead of replacing it, forgets nothing and loses every second batch.
type doubling struct {
	*checkpoints.Inside
	mu    sync.Mutex
	all   map[[2]string][]checkpoints.Item
	calls int
}

func (d *doubling) Save(ctx context.Context, cp checkpoints.Checkpoint, items []checkpoints.Item) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls++
	if d.calls%2 == 0 {
		return nil
	}
	d.all[[2]string{cp.Run, cp.Loop}] = append(d.all[[2]string{cp.Run, cp.Loop}], items...)
	return d.Inside.Save(ctx, cp, items)
}

func (d *doubling) Items(_ context.Context, run, loop string) ([]checkpoints.Item, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.all[[2]string{run, loop}], nil
}

func (*doubling) Forget(context.Context, string) error { return nil }

// leaky shows a checkpoint for every loop.
type leaky struct{ *checkpoints.Inside }

func (leaky) Checkpoint(_ context.Context, run, loop string) (checkpoints.Checkpoint, bool, error) {
	return checkpoints.Checkpoint{Run: run, Loop: loop, Status: checkpoints.Running}, true, nil
}

func TestTheCheckpointSuiteFailsABookThatBreaksItsRules(t *testing.T) {
	for name, fresh := range map[string]func() checkpoints.Book{
		"a book whose every call fails": func() checkpoints.Book { return broken{checkpoints.NewInside()} },
		"a book that doubles, loses and keeps": func() checkpoints.Book {
			return &doubling{Inside: checkpoints.NewInside(), all: map[[2]string][]checkpoints.Item{}}
		},
		"a book that shows a checkpoint for every loop": func() checkpoints.Book { return leaky{checkpoints.NewInside()} },
	} {
		t.Run(name, func(t *testing.T) {
			found := suite.Record(t, func(r suite.T) {
				loops.On(r, loops.Harness{Fresh: func(*testing.T) checkpoints.Book { return fresh() }})
			})
			if len(found) < 2 {
				t.Errorf("the suite found too few broken rules: %v", found)
			}
		})
	}
}
