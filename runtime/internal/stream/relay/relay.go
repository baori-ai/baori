// Package relay follows every run on the hub and hands its events to a broadcaster: stored events in seq order, read
// from the run database in pages of 500 and passed through the reference rule; model text gathered into batches of
// 100 to 200 ms and forwarded whole; and a heartbeat on each run below the driver's idle limit.
package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pages"
)

// Window is how long model text gathers before the relay forwards it as one batch. Text handed in just after a
// flush waits a whole window and text handed in just before waits almost none, so with the guard's own 100 ms
// merging every batch spans 100 to 200 ms.
const Window = 100 * time.Millisecond

// DefaultHeartbeat is the heartbeat of a driver that names none: 5 minutes, below a 10 minute idle limit.
const DefaultHeartbeat = 5 * time.Minute

// TypeText is the type of a forwarded batch of model text. It carries no seq: the hub numbers stored events only.
const TypeText = "model.text"

// Paced is a driver that names its own heartbeat interval and idle limit.
type Paced interface {
	HeartbeatEvery() time.Duration
	IdleLimit() time.Duration
}

// Clock is the time the relay batches and beats by.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

// Options wires a relay: the hub it follows, the run database it reads, the driver it hands to, its clock and log.
type Options struct {
	Hub       *events.Hub
	Events    pages.Reader
	Broadcast stream.Broadcaster
	Clock     Clock
	Logger    *slog.Logger
}

type follow struct {
	next int
	beat time.Time
	text []events.Event
}

// Relay hands a hub's runs to one broadcaster.
type Relay struct {
	options Options
	every   time.Duration
	mu      sync.Mutex
	runs    map[string]*follow
	due     map[string]struct{}
	wake    chan struct{}
}

// New returns a relay watching the hub; it hands nothing on until Run.
func New(options Options) *Relay {
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	r := &Relay{
		options: options, every: Heartbeat(options.Broadcast), runs: map[string]*follow{},
		due: map[string]struct{}{}, wake: make(chan struct{}, 1),
	}
	options.Hub.Watch(r.notified)
	options.Hub.Tap(r.texted)
	return r
}

// Heartbeat is the heartbeat interval of a driver: its own when it names one, DefaultHeartbeat when not.
func Heartbeat(b stream.Broadcaster) time.Duration {
	if paced, ok := b.(Paced); ok {
		return paced.HeartbeatEvery()
	}
	return DefaultHeartbeat
}

func (r *Relay) notified(runID string) {
	r.mu.Lock()
	r.due[runID] = struct{}{}
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Relay) texted(runID string, event events.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run := r.follow(runID)
	run.text = append(run.text, event)
}

func (r *Relay) follow(runID string) *follow {
	run := r.runs[runID]
	if run == nil {
		run = &follow{beat: r.options.Clock.Now()}
		r.runs[runID] = run
	}
	return run
}

// Run hands events on until the context ends.
func (r *Relay) Run(ctx context.Context) error {
	tick := make(chan struct{}, 1)
	go func() {
		for r.options.Clock.Sleep(ctx, Window) == nil {
			select {
			case tick <- struct{}{}:
			default:
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.wake:
			r.publishDue(ctx)
		case <-tick:
			r.publishDue(ctx)
			r.flush(ctx)
		}
	}
}

func (r *Relay) publishDue(ctx context.Context) {
	r.mu.Lock()
	due := r.due
	r.due = map[string]struct{}{}
	r.mu.Unlock()
	for runID := range due {
		if err := r.publishRun(ctx, runID); err != nil {
			r.options.Logger.Warn("a run's events were not broadcast", slog.String("runId", runID),
				slog.String("driver", r.options.Broadcast.Name()), slog.Any("error", err))
		}
	}
}

func (r *Relay) publishRun(ctx context.Context, runID string) error {
	r.mu.Lock()
	next := r.follow(runID).next
	r.mu.Unlock()
	for {
		page, err := pages.Read(r.options.Events, runID, next)
		if err != nil {
			return fmt.Errorf("reading events: %w", err)
		}
		for _, event := range page {
			if err := r.publish(ctx, runID, event); err != nil {
				return err
			}
			next = event.Seq + 1
			r.moved(runID, next, event.Type)
		}
		if !pages.Full(page) {
			return nil
		}
	}
}

func (r *Relay) publish(ctx context.Context, runID string, event events.Event) error {
	reduced, err := r.reduce(runID, int64(event.Seq), event)
	if err != nil {
		return err
	}
	return r.options.Broadcast.Publish(ctx, stream.Event{
		Run: runID, Seq: int64(event.Seq), Type: event.Type,
		Body: reduced,
	})
}

func (r *Relay) moved(runID string, next int, kind string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run := r.follow(runID)
	run.next, run.beat = next, r.options.Clock.Now()
	if kind == events.TypeRunFinished || kind == events.TypeRunError {
		delete(r.runs, runID)
	}
}

// Handed says whether the relay has handed on an event of a run it still follows, so that run's heartbeat is timed
// from the last event it handed on.
func (r *Relay) Handed(runID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	run := r.runs[runID]
	return run != nil && run.next > 0
}

// flush forwards each run's gathered text as one batch and beats every run idle for a heartbeat interval.
func (r *Relay) flush(ctx context.Context) {
	now := r.options.Clock.Now()
	r.mu.Lock()
	batches, idle := map[string][]events.Event{}, []string{}
	for runID, run := range r.runs {
		if len(run.text) > 0 {
			batches[runID], run.text, run.beat = run.text, nil, now
		} else if now.Sub(run.beat) >= r.every {
			idle, run.beat = append(idle, runID), now
		}
	}
	r.mu.Unlock()
	var failed []error
	for runID, batch := range batches {
		failed = append(failed, r.forward(ctx, runID, batch))
	}
	for _, runID := range idle {
		failed = append(failed, r.options.Broadcast.Heartbeat(ctx, runID))
	}
	if err := errors.Join(failed...); err != nil {
		r.options.Logger.Warn("a batch or heartbeat was not broadcast", slog.String("driver",
			r.options.Broadcast.Name()), slog.Any("error", err))
	}
}

func (r *Relay) forward(ctx context.Context, runID string, batch []events.Event) error {
	reduced, err := r.reduce(runID, 0, map[string]any{"type": TypeText, "runId": runID, "batch": batch})
	if err != nil {
		return err
	}
	return r.options.Broadcast.Publish(ctx, stream.Event{Run: runID, Type: TypeText, Body: reduced})
}

func (r *Relay) reduce(runID string, seq int64, value any) (json.RawMessage, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encoding event %d of run %s: %w", seq, runID, err)
	}
	return stream.Reduce(runID, seq, body, r.options.Hub.Refs())
}
