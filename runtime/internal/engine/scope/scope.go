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
	input     []string
}

// New starts a scope with the run input and the input paths whose values are untrusted (ruling A), such as input.body.
func New(input any, untrusted []string) *Scope {
	return &Scope{values: map[string]any{"input": input}, untrusted: map[string]bool{}, input: untrusted}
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
		if s.untrusted[head] || (head == "input" && s.readsUntrustedInput(read)) {
			return true
		}
	}
	return false
}

// readsUntrustedInput tells whether an input read reaches an untrusted field: the field itself, a part of it, or a
// part of the input that holds it.
func (s *Scope) readsUntrustedInput(read string) bool {
	for _, path := range s.input {
		if read == path || strings.HasPrefix(read, path+".") || strings.HasPrefix(path, read+".") {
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
