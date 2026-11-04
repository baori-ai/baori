package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// runWait sleeps through the clock seam. In fakes mode the wait lasts at most shortenedWait, and the events say so.
func (r *runner) runWait(ctx context.Context, a at) store.StepResult {
	length, value, err := r.waitOf(a)
	if err != nil {
		return failureOf(err, 1)
	}
	r.custom(a, events.NameWaitStarted, value)
	if err := r.e.options.Clock.Sleep(ctx, r.waitLength(length)); err != nil {
		return failureOf(err, 1)
	}
	r.custom(a, events.NameWaitEnded, value)
	waited := a.step.For.Text
	if waited == "" {
		waited = a.step.Until
	}
	return store.StepResult{Status: events.StatusDone, Attempt: 1, Output: map[string]any{"waited": waited}}
}

func (r *runner) waitOf(a at) (time.Duration, map[string]any, error) {
	s := a.step
	value := map[string]any{keyStep: ref(a)}
	var length time.Duration
	switch {
	case !s.For.IsZero():
		length = s.For.Value
		value["for"] = s.For.Text
	case s.Until != "":
		until, err := time.Parse(time.RFC3339, s.Until)
		if err != nil {
			return 0, nil, fmt.Errorf("step %s has an until that is not a date and time: %w", a.path, err)
		}
		length = until.Sub(r.e.options.Clock.Now())
		value["until"] = until.UnixMilli()
	default:
		return 0, nil, fmt.Errorf("step %s is a wait with neither for nor until", a.path)
	}
	if r.waitLength(length) != length {
		value["shortened"] = true
	}
	return length, value, nil
}

// runWaitFor pauses the run. Nothing blocks: the run resumes through the store when Deliver finds it waiting.
func (r *runner) runWaitFor(_ context.Context, a at) store.StepResult {
	r.custom(a, events.NameWaitStarted, map[string]any{keyStep: ref(a), "event": a.step.Event})
	return store.StepResult{Status: events.StatusWaiting, Attempt: 1, Awaiting: a.step.Event}
}

// Delivery is an outside event. An empty RunID offers it to every run waiting for that event.
type Delivery struct {
	Event   string
	Source  string
	RunID   string
	Payload any
}

// Deliver gives an outside event to the runs waiting for it and resumes each one once. It returns how many took it; a
// second delivery of the same event finds nobody waiting and changes nothing.
func (e *Engine) Deliver(d Delivery) (int, error) {
	delivered := 0
	for _, status := range []string{store.RunRunning, store.RunWaiting} {
		runs, err := e.options.Store.Runs(status)
		if err != nil {
			return delivered, fmt.Errorf("listing %s runs: %w", status, err)
		}
		count, err := e.deliverToRuns(runs, d)
		delivered += count
		if err != nil {
			return delivered, err
		}
	}
	return delivered, nil
}

func (e *Engine) deliverToRuns(runs []store.Run, d Delivery) (int, error) {
	delivered := 0
	for _, run := range runs {
		if d.RunID != "" && d.RunID != run.ID {
			continue
		}
		took, err := e.deliverTo(run.ID, d)
		if err != nil {
			return delivered, err
		}
		if took {
			delivered++
			e.resume(run.ID)
		}
	}
	return delivered, nil
}

func (e *Engine) deliverTo(runID string, d Delivery) (bool, error) {
	defer e.lockRun(runID)()
	r, err := e.load(runID)
	if err != nil {
		return false, err
	}
	a, res, found := r.awaiting(d)
	if !found {
		return false, nil
	}
	if err := checkAgainst(a.step.Payload, d.Payload); err != nil {
		return false, err
	}
	r.custom(a, events.NameWaitEnded, map[string]any{keyStep: ref(a), "event": d.Event})
	done := res
	done.Status = events.StatusDone
	done.Output = d.Payload
	done.Awaiting = ""
	r.complete(a, done)
	return true, r.failed()
}

func (r *runner) awaiting(d Delivery) (at, store.StepResult, bool) {
	for _, path := range slices.Sorted(maps.Keys(r.saved)) {
		res := r.saved[path]
		if res.Status != events.StatusWaiting || res.Awaiting != d.Event {
			continue
		}
		a := r.atPath(path, res)
		if a.step.Source == "" || a.step.Source == d.Source {
			return a, res, true
		}
	}
	return at{}, store.StepResult{}, false
}

// atPath rebuilds a paused step from the plan and its saved result, so an answer can finish it after a pause.
func (r *runner) atPath(path string, res store.StepResult) at {
	var step *plan.Step
	plan.Walk(r.top, func(found string, s *plan.Step) {
		if found == path {
			step = s
		}
	})
	return at{step: step, path: path, span: res.SpanID, started: res.Started, frame: frame{parent: r.run.RootSpan}}
}

func (r *runner) complete(a at, res store.StepResult) {
	r.emitFinished(a, res)
	r.save(a.path, res)
}
