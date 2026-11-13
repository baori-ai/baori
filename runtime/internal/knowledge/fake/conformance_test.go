package fake_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/conformance"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

func fresh() wire.Driver {
	return fake.New()
}

func TestKnowledgeConformanceDriverChecksOnTheFake(t *testing.T) {
	conformance.Driver(t, conformance.Harness{Fresh: fresh})
}

func TestKnowledgeConformanceGuardChecksOnTheFake(t *testing.T) {
	conformance.Guard(t, fresh)
}

type kept struct{ wire.Driver }

func (k kept) Declare() wire.Declaration {
	declared := k.Driver.Declare()
	declared.Durable = true
	return declared
}

func TestConformanceRestartCheckRunsAndPassesOnADriverThatKeepsItsStore(t *testing.T) {
	conformance.Driver(t, conformance.Harness{
		Fresh:   func() wire.Driver { return kept{fake.New()} },
		Restart: func(d wire.Driver) wire.Driver { return kept{d.(kept).Driver} },
	})
}
