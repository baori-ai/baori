package engine_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func personalMemoryPlan(shape string) *plan.Plan {
	return &plan.Plan{Plan: 1, Agent: "notes", Version: "1", Memory: []string{"customer-notes:read"}, Steps: []plan.Step{{
		ID: "recall", Kind: plan.KindMemory, Memory: "customer-notes", Verb: plan.VerbRecall,
		SubjectKind: subjectKind, Shape: json.RawMessage(shape),
	}}}
}

func liveEngine(store *memorystep.Store) *engine.Engine {
	return engine.New(engine.Options{
		Store: memory.New(), Worker: workertest.New(), Hub: events.NewHub(), Mode: engine.ModeLive,
		Logger: discardLogger(), Memory: store,
	})
}

func TestAc70LiveModeRefusesAtLoadAPersonalMemoryWhileBAORIMEMORYKEYIsUnset(t *testing.T) {
	personal := `{"type":"object","properties":{"email":{"type":"string","dataClass":"personal"}}}`
	e := liveEngine(&memorystep.Store{NoDriver: "the live store arrives in run 2"})
	defer e.Close()
	err := e.Check(personalMemoryPlan(personal))
	if !errors.Is(err, engine.ErrRefused) || !strings.Contains(err.Error(), "set BAORI_MEMORY_KEY to 32 random bytes") {
		t.Fatalf("got %v", err)
	}
	plain := `{"type":"object","properties":{"contacts":{"type":"number","default":0}}}`
	if err := e.Check(personalMemoryPlan(plain)); err != nil {
		t.Fatalf("a memory with no personal field was refused: %v", err)
	}
	fakes := engine.New(engine.Options{
		Store: memory.New(), Worker: workertest.New(), Hub: events.NewHub(), Mode: engine.ModeFakes,
		Logger: discardLogger(),
	})
	defer fakes.Close()
	if err := fakes.Check(personalMemoryPlan(personal)); err != nil {
		t.Fatalf("fakes mode refused it: %v", err)
	}
}
