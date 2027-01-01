// Package turns holds one lock for each name, where an urgent caller goes before all that only wait.
package turns

import (
	"slices"
	"strings"
	"sync"
)

// Locks holds one lock for each name that is held. A caller that waits for one is let in by the caller before it, in
// the order they came, but an urgent one goes before all that are not.
type Locks struct {
	mu   sync.Mutex
	held map[string]*line
}

// line is who waits for one lock that is held: each waits until its own channel is closed.
type line struct {
	urgent, others []chan struct{}
}

// Take waits for a lock and gives the function that frees it.
func (l *Locks) Take(key string, urgent bool) func() {
	free := func() { l.free(key) }
	l.mu.Lock()
	if l.held == nil {
		l.held = map[string]*line{}
	}
	one, busy := l.held[key]
	if !busy {
		key = strings.Clone(key)
		l.held[key] = &line{}
		l.mu.Unlock()
		return free
	}
	turn := make(chan struct{})
	if urgent {
		one.urgent = append(one.urgent, turn)
	} else {
		one.others = append(one.others, turn)
	}
	l.mu.Unlock()
	<-turn
	return free
}

// free hands the lock to the next that waits, and forgets it when none does.
func (l *Locks) free(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	one := l.held[key]
	waiting := &one.others
	if len(one.urgent) > 0 {
		waiting = &one.urgent
	}
	if len(*waiting) == 0 {
		delete(l.held, key)
		return
	}
	close((*waiting)[0])
	*waiting = slices.Delete(*waiting, 0, 1)
}
