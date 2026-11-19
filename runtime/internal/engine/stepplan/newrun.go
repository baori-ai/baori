package stepplan

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Fresh is what a new run is made of: who and what started it, the plan it runs, and the worker generation and mode
// it runs on. A run with no thread starts its own.
type Fresh struct {
	Agent, Thread, Mode, Entry string
	Queued                     bool
	Input                      any
	Plan                       []byte
	Created                    time.Time
	Worker                     int
	Actor                      events.Actor
}

// NewRun gives the record of a new run, its ids drawn from hex: running, or queued when a control queues it.
func NewRun(hex func(size int) string, f Fresh) store.Run {
	thread := f.Thread
	if thread == "" {
		thread = "thread_" + hex(IDSize)
	}
	return store.Run{
		ID: "run_" + hex(IDSize), Agent: f.Agent, ThreadID: thread, Mode: f.Mode,
		Status: map[bool]string{false: store.RunRunning, true: store.RunQueued}[f.Queued], Input: f.Input, Plan: f.Plan,
		TraceID: hex(TraceSize), RootSpan: hex(SpanSize), Created: f.Created, Worker: f.Worker, Actor: f.Actor,
		Entry: f.Entry,
	}
}
