package slice

// LaneWatch gives one loop its lanes page by page. A page that met a rate limit, or a store with fewer free
// connections than lanes, halves them for the next page, never below one; a clean page adds one back, up to what the
// policy allows. A signal nobody knows changes nothing. What it learned lives in this process, so a loop that goes on
// in the next invocation starts at the policy's lanes again.
type LaneWatch struct {
	Policy Policy
	Loop   LoopRef
	// lanes is what the last page was given before the items left cut it; zero before the first page.
	lanes int
}

// Next gives the lanes of the page about to run.
func (w *LaneWatch) Next(signals LaneSignals) int {
	allowed := w.Policy.LanesAllowed(w.Loop, signals)
	first := w.lanes == 0
	if first {
		w.lanes = allowed
	}
	next := min(w.lanes+1, allowed)
	switch {
	case signals.RateLimited || signals.Store.short(w.lanes):
		w.lanes = max(1, w.lanes/2)
	case !first && !signals.Store.short(next):
		w.lanes = next
	}
	return min(w.lanes, allowed)
}

// Room is what the store's connection pool has left. The zero value is a store with no pool, which says nothing.
type Room struct {
	// Pooled is true for a store that opens at most a set number of connections.
	Pooled bool
	// Free is how many more connections the pool can give out now.
	Free int
}

func (r Room) short(lanes int) bool {
	return r.Pooled && r.Free < lanes
}
