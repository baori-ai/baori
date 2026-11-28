package groupsplit

import "sync"

// First keeps the first outcome that ended a group whose children may run at once; the zero outcome goes on.
type First[F comparable] struct {
	mu    sync.Mutex
	first *F
}

// Next says whether the group goes on after a child's outcome, keeping the first outcome that ends it.
func (f *First[F]) Next(outcome F) bool {
	var next F
	if outcome == next {
		return true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.first == nil {
		f.first = &outcome
	}
	return false
}

// Ended gives the first outcome that ended the group, and whether one did.
func (f *First[F]) Ended() (F, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.first == nil {
		var next F
		return next, false
	}
	return *f.first, true
}
