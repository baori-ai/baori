// Package drivers counts the goroutines that drive runs, under a lock, so a driver started while Wait is waiting is
// counted and waited for. sync.WaitGroup forbids that: Add on an empty group concurrent with Wait is a race.
package drivers

import "sync"

// Set is the live drivers of one engine.
type Set struct {
	mu   sync.Mutex
	idle *sync.Cond
	live int
}

// New returns a set with no live driver.
func New() *Set {
	s := &Set{}
	s.idle = sync.NewCond(&s.mu)
	return s
}

// Go counts a driver and runs it on its own goroutine.
func (s *Set) Go(work func()) {
	s.mu.Lock()
	s.live++
	s.mu.Unlock()
	go func() {
		defer s.done()
		work()
	}()
}

func (s *Set) done() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live--
	if s.live == 0 {
		s.idle.Broadcast()
	}
}

// Wait returns once no driver is live, including one started while it waited.
func (s *Set) Wait() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.live > 0 {
		s.idle.Wait()
	}
}
