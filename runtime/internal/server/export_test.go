package server

import (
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
