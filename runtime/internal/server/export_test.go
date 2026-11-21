package server

import (
	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// WithBrokenSchema makes the set behave as when the embedded schema does not compile.
func (p *Plans) WithBrokenSchema(err error) {
	p.ready = func() error { return err }
}

// Summarize is summarize, for the tests.
func Summarize(run store.Run, stream []events.Event) RunRow {
	return summarize(run, stream)
}

// MayAgentAs is mayAgent for a console session of the person given, for the tests.
func (s *Server) MayAgentAs(person callers.Person, agent string) bool {
	return s.mayAgent(caller{verdict: door.Verdict{Actor: person.Actor(), Person: &person}}, agent)
}

// Patterns is every route pattern Handler registers, mounts included, in order.
func (s *Server) Patterns() []string {
	var patterns []string
	s.registered = func(pattern string) { patterns = append(patterns, pattern) }
	defer func() { s.registered = nil }()
	s.Handler()
	return patterns
}
