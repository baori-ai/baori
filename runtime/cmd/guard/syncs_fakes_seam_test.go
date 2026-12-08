package main

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func handbookSet() *plan.Step {
	return &plan.Step{Set: librarySet, Sources: []plan.KnowledgeSource{
		{Kind: plan.SourceConnection, Connection: libraryConnection, Location: libraryPlace},
	}}
}

func TestAFakesGuardReadsAConnectionSourceThroughTheWorkerAndBuildsNoLiveExecutor(t *testing.T) {
	fakes := sourcesOf(serving{options: serveOptions{Mode: engine.ModeFakes}}, libraryTable("https://far.example"), nil)
	if fakes == nil || fakes.executor != nil || fakes.fakes == nil {
		t.Fatalf("a fakes guard got %+v: want the worker source and no live executor", fakes)
	}
	readers := fakes.readers(handbookSet())
	read, ok := readers[0].(knowledge.Connection)
	if len(readers) != 1 || !ok {
		t.Fatalf("want the library read as a connection source, got %d readers", len(readers))
	}
	if _, live := read.Caller.(*connector.Executor); live {
		t.Fatal("a fakes sync calls its source through the live executor")
	}
	known := &knowledgestep.Store{Driver: knowledgefake.New()}
	if syncsOf(serving{}, nil, engineParts{knowledge: known}, fakes) == nil || known.AtSource != nil {
		t.Fatalf("a fakes guard asks at the source through %#v: want nothing", known.AtSource)
	}
	if sourcesOf(serving{options: serveOptions{Mode: engine.ModeFakes}}, nil, nil) != nil {
		t.Fatal("a guard with no connections table reads connection sources")
	}
}

func TestTheGuardTellsTheSyncServiceItsWorkersOnceItsEngineIsBuilt(t *testing.T) {
	e := engine.New(engine.Options{Logger: discard()})
	t.Cleanup(e.Close)
	service := withRuns(&syncs.Service{}, nil, nil, e)
	if service.Workers == nil {
		t.Fatal("the sync service was not told the guard's workers")
	}
}
