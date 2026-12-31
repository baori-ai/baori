package ledger

import (
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Counts is how far each running loop of a run got, by the loop's path. The zero value holds none.
type Counts struct {
	mu    sync.Mutex
	loops map[string]*Count
}

// Start counts a loop from the items a checkpoint kept, with no total known yet.
func (c *Counts) Start(path string, finished int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loops == nil {
		c.loops = map[string]*Count{}
	}
	c.loops[path] = &Count{Finished: finished, Total: -1}
}

// Finished counts one more finished item of a loop that was started.
func (c *Counts) Finished(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loops[path].Finished++
}

// Left keeps how many items a loop has in all, from the items left as a page starts; below zero says nothing.
func (c *Counts) Left(path string, left int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if count := c.loops[path]; count != nil && left >= 0 {
		count.Total = count.Finished + left
	}
}

// Estimate is what the work left would cost, as run.parked says it: for the items left of the innermost loop around
// the step, or the worst case of the refused call outside a loop.
func (c *Counts) Estimate(
	path string, worst *events.Cost, saved map[string]store.StepResult, callsModel func(path string) bool,
) map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	around := ""
	for loop := range c.loops {
		if strings.HasPrefix(path, loop+"/") && len(loop) > len(around) {
			around = loop
		}
	}
	if around == "" {
		return OfCall(worst)
	}
	return c.loops[around].Loop(around, saved, callsModel).Estimate()
}
