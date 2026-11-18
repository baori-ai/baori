// Package fence says a parallel group has ended for its writes: a sibling failed or stopped. A fence reaches every
// step under its group, and the fences of the groups around it reach them too.
package fence

import "sync"

// Fence is the fence of one parallel group, inside the fence of the group around it, if any.
type Fence struct {
	outer   *Fence
	mu      sync.Mutex
	sibling string
}

// New gives the fence of a group inside the fence outer, which may be nil.
func New(outer *Fence) *Fence {
	return &Fence{outer: outer}
}

// Raise marks the group ended by a sibling; the first sibling to end it is the one it names.
func (f *Fence) Raise(sibling string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sibling == "" {
		f.sibling = sibling
	}
}

// RaisedBy names the sibling that ended a group around this step, or nothing.
func (f *Fence) RaisedBy() string {
	for at := f; at != nil; at = at.outer {
		at.mu.Lock()
		sibling := at.sibling
		at.mu.Unlock()
		if sibling != "" {
			return sibling
		}
	}
	return ""
}
