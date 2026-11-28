package azure_test

import (
	"context"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// recordedHeld is a wakes.Scheduler that records what the driver armed and cancelled in the held-wakes store.
type recordedHeld struct {
	mu        sync.Mutex
	once      []wakes.Wake
	repeated  []wakes.Wake
	cadences  []entries.Schedule
	cancelled []string
}

func (h *recordedHeld) Once(_ context.Context, wake wakes.Wake) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.once = append(h.once, wake)
	return nil
}

func (h *recordedHeld) Repeat(_ context.Context, wake wakes.Wake, cadence entries.Schedule) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.repeated, h.cadences = append(h.repeated, wake), append(h.cadences, cadence)
	return nil
}

func (h *recordedHeld) Cancel(_ context.Context, wake wakes.Wake) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cancelled = append(h.cancelled, wake.Name)
	return nil
}
