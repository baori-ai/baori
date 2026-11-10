package events

import "sync"

// Hub wakes up readers of a run's stream. A reader re-reads the store from its last seq, so a wake-up carries no data
// and a slow reader never holds the run back.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan struct{}]struct{}
	live *Live
	taps []func(runID string, event Event)
}

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{subs: map[string]map[chan struct{}]struct{}{}, live: NewLive()}
}

// Subscribe registers a reader for a run and returns its wake-up channel and the function that removes it.
func (h *Hub) Subscribe(runID string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[runID] == nil {
		h.subs[runID] = map[chan struct{}]struct{}{}
	}
	h.subs[runID][ch] = struct{}{}
	return ch, func() { h.remove(runID, ch) }
}

func (h *Hub) remove(runID string, ch chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subs[runID], ch)
	if len(h.subs[runID]) == 0 {
		delete(h.subs, runID)
	}
}

// Notify wakes every reader of a run without ever blocking: a reader already due a wake-up keeps the one it has.
func (h *Hub) Notify(runID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[runID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Live is the streamed text the hub holds for the event streams.
func (h *Hub) Live() *Live {
	return h.live
}

// Text keeps a model.text of a run and wakes its readers; it is never stored in the event log.
func (h *Hub) Text(runID string, event Event) {
	h.live.Add(runID, event)
	h.mu.Lock()
	taps := h.taps
	h.mu.Unlock()
	for _, tap := range taps {
		tap(runID, event)
	}
	h.Notify(runID)
}

// Tap is given every model.text the hub is handed, as it is handed it, such as for a check that no key is in one.
func (h *Hub) Tap(tap func(runID string, event Event)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.taps = append(h.taps, tap)
}
