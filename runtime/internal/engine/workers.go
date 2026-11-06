package engine

import (
	"fmt"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Workers is every worker the guard has started runs on, by generation. A run keeps the generation it started on until
// it ends; new runs take the current one.
type Workers struct {
	mu      sync.Mutex
	all     []workerEntry
	current int
}

type workerEntry struct {
	address string
	worker  Worker
}

// NewWorkers returns a set holding one worker, generation zero.
func NewWorkers(address string, first Worker) *Workers {
	return &Workers{all: []workerEntry{{address: address, worker: first}}}
}

// Add makes a new worker the current one and gives its generation.
func (w *Workers) Add(address string, worker Worker) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.all = append(w.all, workerEntry{address: address, worker: worker})
	w.current = len(w.all) - 1
	return w.current
}

// Current gives the generation new runs start on.
func (w *Workers) Current() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.current
}

// at gives the worker of a generation. Only a generation this set gave out is ever stored on a run.
func (w *Workers) at(generation int) Worker {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.all[generation].worker
}

// WorkerStatus is one worker as GET /api/workers shows it: a worker that is not current and has no live run is done.
type WorkerStatus struct {
	Address  string `json:"address"`
	Current  bool   `json:"current"`
	LiveRuns int    `json:"liveRuns"`
}

func (w *Workers) statuses(live map[int]int) []WorkerStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	statuses := make([]WorkerStatus, 0, len(w.all))
	for generation, entry := range w.all {
		statuses = append(statuses, WorkerStatus{
			Address: entry.address, Current: generation == w.current, LiveRuns: live[generation],
		})
	}
	return statuses
}

// Workers lists every worker with its live runs. Running, waiting and parked runs all hold their worker.
func (e *Engine) Workers() ([]WorkerStatus, error) {
	runs, err := e.options.Store.Runs("")
	if err != nil {
		return nil, fmt.Errorf("listing the runs: %w", err)
	}
	return e.options.Workers.statuses(liveByGeneration(runs)), nil
}

func liveByGeneration(runs []store.Run) map[int]int {
	live := map[int]int{}
	for _, run := range runs {
		if !finalStatus(run.Status) {
			live[run.Worker]++
		}
	}
	return live
}

// AddWorker makes a new worker current for every run started from now on.
func (e *Engine) AddWorker(address string, worker Worker) int {
	return e.options.Workers.Add(address, worker)
}

// worker gives the worker this run started on, including after a resume, an answer or a settlement.
func (r *runner) worker() Worker {
	return r.e.options.Workers.at(r.run.Worker)
}
