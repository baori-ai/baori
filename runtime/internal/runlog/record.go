package runlog

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// Writer is the one way into the run log: every step is cleaned for the environment, with the secrets the guard holds
// now, before the store writes it (INV-8).
type Writer struct {
	Store       *Store
	Environment string
	// Secrets gives every secret value the guard's secrets reader holds; nil withholds by field name only.
	Secrets func() []string
}

// Record cleans one step of a run and writes it. A run id the contract does not allow is made safe first.
func (w *Writer) Record(runID string, started time.Time, step Step) error {
	var secrets []string
	if w.Secrets != nil {
		secrets = w.Secrets()
	}
	cleaned := cleaner{environment: w.Environment, secrets: secrets}.clean(step)
	return w.Store.append(w.Environment, safeRunID(runID), started, cleaned)
}

// Events reads a run's stored events from a seq on, that seq included; the guard's run store is one.
type Events interface {
	Events(runID string, from int) ([]events.Event, error)
}

// Recorder follows the event hub and writes each finished step, tool result and run error of every run to the
// Writer. The hub only says which run has new events; the recorder reads them from the store on its own goroutine, so
// a run never waits for the log.
type Recorder struct {
	writer *Writer
	events Events
	logger *slog.Logger
	mu     sync.Mutex
	due    map[string]struct{}
	runs   map[string]*follow
	wake   chan struct{}
}

// maxFollowed is how many runs the recorder follows before it lets go of the finished ones.
const maxFollowed = 4096

// follow is where the recorder stands in one run: the next seq to read, when the run started and whether it ended.
type follow struct {
	next     int
	started  time.Time
	finished bool
}

// NewRecorder makes a recorder; hand Notified to the hub's Watch and run Run.
func NewRecorder(writer *Writer, stored Events, logger *slog.Logger) *Recorder {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Recorder{
		writer: writer, events: stored, logger: logger, due: map[string]struct{}{}, runs: map[string]*follow{},
		wake: make(chan struct{}, 1),
	}
}

// Notified marks a run as having new events. It never blocks.
func (r *Recorder) Notified(runID string) {
	r.mu.Lock()
	r.due[runID] = struct{}{}
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Run writes what is due until the context ends.
func (r *Recorder) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
			r.Drain()
		}
	}
}

// Drain writes the new events of every run that is due, now.
func (r *Recorder) Drain() {
	r.mu.Lock()
	due := r.due
	r.due = map[string]struct{}{}
	r.mu.Unlock()
	for runID := range due {
		r.drainRun(runID)
	}
}

func (r *Recorder) drainRun(runID string) {
	run := r.runs[runID]
	if run == nil {
		run = &follow{}
		r.runs[runID] = run
	}
	stored, err := r.events.Events(runID, run.next)
	if err != nil {
		r.logger.Warn("the run log could not read a run's events", slog.String("run", runID), slog.Any("error", err))
		return
	}
	for _, event := range stored {
		run.next = max(run.next, event.Seq+1)
		if run.started.IsZero() {
			run.started = event.Timestamp.Time
		}
		if step, ok := stepOf(event); ok {
			if err := r.writer.Record(runID, run.started, step); err != nil {
				r.logger.Warn("the run log could not write a step; check BAORI_RUN_LOG_DIR", slog.String("run", runID),
					slog.Any("error", err))
			}
		}
		run.finished = run.finished || event.Type == events.TypeRunFinished || event.Type == events.TypeRunError
	}
	r.forget()
}

// forget lets go of finished runs once more than maxFollowed are followed, so a late wake-up of a run that just
// finished is not written twice and the map stays bounded.
func (r *Recorder) forget() {
	if len(r.runs) <= maxFollowed {
		return
	}
	for runID, run := range r.runs {
		if run.finished {
			delete(r.runs, runID)
		}
	}
}

// stepOf is the log step an event gives: a finished step, a tool result or a run error; any other event gives none.
func stepOf(event events.Event) (Step, bool) {
	step := Step{At: event.Timestamp.Time, Code: event.Code}
	if event.Trace != nil {
		step.TraceID = event.Trace.TraceID
	}
	switch event.Type {
	case events.TypeStepFinished:
		return finished(step, event), true
	case events.TypeToolCallResult:
		step.Step = event.ToolCallName
		if event.Service != "" {
			step.Step = event.Service + ":" + event.ToolCallName
		}
		step.Answer = answerOf(event)
		return step, true
	case events.TypeRunError:
		step.Step = "run"
		if step.Code == "" {
			step.Code = "run-error"
		}
		step.Answer = nilIfEmpty(event.Message)
		return step, true
	}
	return Step{}, false
}

// finished is the step a STEP_FINISHED event gives: its path or name, its status as the code when it did not finish
// done, and its output as the answer.
func finished(step Step, event events.Event) Step {
	step.Step = event.StepName
	if event.Step != nil && event.Step.Path != "" {
		step.Step = event.Step.Path
	}
	if step.Code == "" && event.Status != "" && event.Status != events.StatusDone {
		step.Code = event.Status
	}
	step.Answer = event.Output
	return step
}

func answerOf(event events.Event) any {
	if event.Content != "" {
		return event.Content
	}
	return event.Result
}

func nilIfEmpty(text string) any {
	if text == "" {
		return nil
	}
	return text
}
