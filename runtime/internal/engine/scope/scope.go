package scope

import (
	"maps"
	"slices"
	"strings"
	"sync"
)

// Scope is a run's context: the input and each finished step's output under its key. It is rebuilt from the store on
// resume, because finished steps replay their saved results into it.
type Scope struct {
	mu        sync.Mutex
	values    map[string]any
	untrusted map[string]bool
	paths     []string
	// sets counts the values set, so a loop's items share one base while nothing changes.
	sets     int
	shared   *Base
	sharedAt int
	// base is what a loop made this scope from, and own the keys set on it since; both are nil on the run's scope.
	base *Base
	own  map[string]bool
}

// New starts a scope with the run input and the input paths whose values are untrusted (ruling A), such as input.body.
func New(input any, untrusted []string) *Scope {
	return &Scope{values: map[string]any{"input": input}, untrusted: map[string]bool{}, paths: slices.Clone(untrusted)}
}

// Set saves a step's output under its key: wholly untrusted, or with only the named fields untrusted, as a recall gives
// back the trust each field of a record keeps (rule 10).
func (s *Scope) Set(key string, value any, untrusted bool, fields ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
	s.sets++
	if s.own != nil {
		s.own[key] = true
	}
	s.untrusted[key] = untrusted
	s.paths = slices.DeleteFunc(s.paths, func(path string) bool { return strings.HasPrefix(path, key+".") })
	for _, field := range fields {
		s.paths = append(s.paths, key+"."+field)
	}
}

// Child is a copy of the scope for one item of a loop: it sees everything the scope holds, and what is set on it
// stays on it.
func (s *Scope) Child() *Scope {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &Scope{
		values: maps.Clone(s.values), untrusted: maps.Clone(s.untrusted), paths: slices.Clone(s.paths),
		base: s.frozen(), own: map[string]bool{},
	}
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
		if s.untrusted[head] || s.readsUntrustedPath(read) {
			return true
		}
	}
	return false
}

// readsUntrustedPath tells whether a read reaches an untrusted field of the input or of a step's output: the field
// itself, a part of it, or a part of the value that holds it.
func (s *Scope) readsUntrustedPath(read string) bool {
	for _, path := range s.paths {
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
