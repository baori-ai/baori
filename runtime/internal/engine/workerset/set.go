// Package workerset holds every worker a guard has started runs on, by generation.
package workerset

import (
	"sync"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Status is one worker as GET /api/workers shows it: a worker that is not current and has no live run is done.
type Status struct {
	Generation int    `json:"generation"`
	Address    string `json:"address"`
	Current    bool   `json:"current"`
	LiveRuns   int    `json:"liveRuns"`
}

// Set is the workers by generation. A run keeps the generation it started on until it ends; new runs take the current
// one.
type Set[W any] struct {
	mu      sync.Mutex
	all     []entry[W]
	current int
}

type entry[W any] struct {
	address string
	worker  W
}

// New returns a set holding one worker, generation zero.
func New[W any](address string, first W) *Set[W] {
	return &Set[W]{all: []entry[W]{{address: address, worker: first}}}
}

// Add makes a new worker the current one and gives its generation.
func (s *Set[W]) Add(address string, worker W) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all = append(s.all, entry[W]{address: address, worker: worker})
	s.current = len(s.all) - 1
	return s.current
}

// Current gives the generation new runs start on.
func (s *Set[W]) Current() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

// At gives the worker of a generation. Only a generation this set gave out is ever stored on a run.
func (s *Set[W]) At(generation int) W {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.all[generation].worker
}

// Statuses lists every worker with the live runs counted per generation.
func (s *Set[W]) Statuses(live map[int]int) []Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	statuses := make([]Status, 0, len(s.all))
	for generation, held := range s.all {
		statuses = append(statuses, Status{
			Generation: generation, Address: held.address, Current: generation == s.current, LiveRuns: live[generation],
		})
	}
	return statuses
}

// StatusesOf lists every worker with the runs given that are not final counted against the generation they hold.
// Running, waiting and parked runs all hold their worker.
func (s *Set[W]) StatusesOf(runs []store.Run, final func(status string) bool) []Status {
	live := map[int]int{}
	for _, run := range runs {
		if !final(run.Status) {
			live[run.Worker]++
		}
	}
	return s.Statuses(live)
}
