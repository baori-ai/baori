package viewlink

import "sync"

// Counts counts views: answered, and refused by code.
type Counts struct {
	mu       sync.Mutex
	answered int
	refused  map[string]int
}

// Answered is how many views were answered.
func (c *Counts) Answered() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.answered
}

// Refused is how many views were refused, by code.
func (c *Counts) Refused() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]int, len(c.refused))
	for code, n := range c.refused {
		out[code] = n
	}
	return out
}

func (c *Counts) add(code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if code == "" {
		c.answered++
		return
	}
	if c.refused == nil {
		c.refused = map[string]int{}
	}
	c.refused[code]++
}
