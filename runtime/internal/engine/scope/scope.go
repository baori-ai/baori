package scope

import (
	"maps"
	"strings"
	"sync"
)

// Scope is a run's context: the input and each finished step's output under its key. It is rebuilt from the store on
// resume, because finished steps replay their saved results into it.
type Scope struct {
	mu        sync.Mutex
	values    map[string]any
	untrusted map[string]bool
}

// New starts a scope with the run input.
func New(input any) *Scope {
	return &Scope{values: map[string]any{"input": input}, untrusted: map[string]bool{}}
}

// Set saves a step's output under its key.
func (s *Scope) Set(key string, value any, untrusted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
	s.untrusted[key] = untrusted
}

// Snapshot copies the values.
func (s *Scope) Snapshot() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.values)
}

// ReadsUntrusted tells whether any read comes from outside content.
func (s *Scope) ReadsUntrusted(reads []string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, read := range reads {
		head, _, _ := strings.Cut(read, ".")
		if s.untrusted[head] {
			return true
		}
	}
	return false
}

// Lookup follows a dotted context path such as order.id.
func (s *Scope) Lookup(path string) (any, bool) {
	return LookupIn(s.Snapshot(), path)
}

// LookupIn follows a dotted context path through the values.
func LookupIn(values map[string]any, path string) (any, bool) {
	var current any = values
	for part := range strings.SplitSeq(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}
