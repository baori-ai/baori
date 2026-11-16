package telemetry

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	queueSize  = 256
	flushLimit = 2 * time.Second
	logKey     = "connection"
)

// Exporter is a store that exports each run's trace once the run ends, whether it ended before or after a restart:
// it sees RUN_FINISHED and RUN_ERROR as they are appended, reads the run back and sends its trace in the background.
// A collector that is down, slow or refusing never fails, delays or blocks a run, nor the guard's stop.
type Exporter struct {
	store.Store
	collector Collector
	logger    *slog.Logger
	queue     chan string
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	mu        sync.Mutex
	closed    bool
	dropped   int
}

// Wrap starts exporting the runs that end in the store to the collector.
func Wrap(inner store.Store, collector Collector, logger *slog.Logger) *Exporter {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Exporter{
		Store: inner, collector: collector, logger: logger, queue: make(chan string, queueSize),
		ctx: ctx, cancel: cancel, done: make(chan struct{}),
	}
	go e.work()
	return e
}

// AppendEvent appends as the store does and, when the event ends the run, queues the run's trace.
func (e *Exporter) AppendEvent(runID string, event store.Event) (int, error) {
	seq, err := e.Store.AppendEvent(runID, event)
	if err == nil && (event.Type == events.TypeRunFinished || event.Type == events.TypeRunError) {
		e.enqueue(runID)
	}
	return seq, err
}

func (e *Exporter) enqueue(runID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	select {
	case e.queue <- runID:
	default:
		e.logger.Warn("trace export dropped a trace, its queue is full", logKey, e.collector.Connection)
	}
}

func (e *Exporter) work() {
	defer close(e.done)
	for runID := range e.queue {
		if e.ctx.Err() != nil {
			e.dropped++
			continue
		}
		e.export(runID)
	}
}

func captures(plan json.RawMessage) bool {
	var read struct {
		CaptureContent bool `json:"captureContent"`
	}
	_ = json.Unmarshal(plan, &read)
	return read.CaptureContent
}

func (e *Exporter) export(runID string) {
	run, _, err := e.LoadRun(runID)
	if err != nil {
		return
	}
	stored, err := e.Events(runID, 0)
	if err != nil {
		return
	}
	body, err := Encode(Spans(run, stored, captures(run.Plan)))
	if err != nil {
		return
	}
	last := e.deliver(body)
	if e.ctx.Err() != nil && last.status != http.StatusOK {
		e.dropped++
		return
	}
	e.report(last)
}

// deliver sends one trace, retried up to four times after a retryable answer, each wait its Retry-After or a doubling
// backoff, cut short when the guard stops.
func (e *Exporter) deliver(body []byte) sent {
	last := e.collector.send(e.ctx, body)
	wait := firstWait
	for range retries {
		if !last.retry || !e.pause(max(last.wait, wait)) {
			return last
		}
		wait = min(wait*2, mostWait)
		last = e.collector.send(e.ctx, body)
	}
	return last
}

func (e *Exporter) pause(wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-e.ctx.Done():
		return false
	}
}

func (e *Exporter) report(last sent) {
	switch {
	case last.status == http.StatusOK && last.rejected > 0:
		e.logger.Warn("trace export partly dropped: the collector refused some spans", logKey,
			e.collector.Connection, "rejected", last.rejected)
	case last.status != http.StatusOK:
		e.logger.Warn("trace export dropped a trace", logKey, e.collector.Connection, "status", last.status)
	}
}

// Close flushes the traces still waiting for a short bounded time, drops the rest with one log line and closes the
// store, so the guard's stop is never blocked by a collector.
func (e *Exporter) Close() error {
	e.mu.Lock()
	if !e.closed {
		e.closed = true
		close(e.queue)
	}
	e.mu.Unlock()
	timer := time.NewTimer(flushLimit)
	select {
	case <-e.done:
	case <-timer.C:
		e.cancel()
		<-e.done
	}
	timer.Stop()
	e.cancel()
	if e.dropped > 0 {
		e.logger.Warn("trace export dropped traces at stop", logKey, e.collector.Connection, "traces", e.dropped)
	}
	return e.Store.Close()
}
