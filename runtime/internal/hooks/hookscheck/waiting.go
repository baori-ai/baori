package hookscheck

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/rank"
	"github.com/baori-ai/baori/runtime/internal/memory"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// A read path of an agent, giving its answer for the waiting customer and the waiting passage.
type readPath struct {
	name string
	read func(ctx context.Context) (any, error)
}

// HidesWaiting stores a waiting memory entry and a waiting knowledge entry, each holding the canary, beside approved
// ones, and reads them back on every read path an agent has: memory recall, get and list, knowledge words search,
// meaning search where the store has it, rank, subject:show and a built-in tool. No answer holds the canary, while the
// approved entries still answer and the store itself still keeps the waiting ones.
func HidesWaiting(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Fresh(t)
	layer := Layer(s)
	put(t, layer, "c-1", 0, "refund", Learned(hooks.StateApproved))
	put(t, layer, "c-2", 0, Canary, Learned(hooks.StateWaiting))
	storeDoc(t, s, layer, "refund-days", "refunds are paid within five days", Learned(hooks.StateApproved))
	storeDoc(t, s, layer, "refund-limit", "refunds over forty need a manager "+Canary, Learned(hooks.StateWaiting))
	raw, err := s.Knowledge.SearchWords(ctx, Words("refunds manager"))
	must(t, err)
	want(t, Holds(t, raw, Canary), "the store does not keep the waiting passage, so the check proves nothing: %+v", raw)
	for _, path := range readPaths(t, s, layer) {
		answer, err := path.read(ctx)
		must(t, err)
		want(t, !Holds(t, answer, Canary), "%s answered the waiting entry: %+v", path.name, answer)
	}
	approved, err := knowledge.Search(ctx, layer.KnowledgeDriver(), knowledge.Query{Set: Set, Question: "refunds paid"})
	must(t, err)
	want(t, Holds(t, approved, "five days"), "the approved passage was hidden too: %+v", approved)
	shown, err := recall(ctx, layer, "c-1")
	must(t, err)
	want(t, Holds(t, shown, "refund"), "the approved record was hidden too: %+v", shown)
}

func readPaths(t *testing.T, s Stores, layer *hooks.Hooked) []readPath {
	t.Helper()
	question := "refunds forty manager"
	paths := []readPath{
		{"memory recall", func(ctx context.Context) (any, error) { return recall(ctx, layer, "c-2") }},
		{"memory get", func(ctx context.Context) (any, error) {
			record, found, err := layer.MemoryDriver().Get(ctx, KeyOf("c-2"))
			return map[string]any{"record": record, "found": found}, err
		}},
		{"memory list", func(ctx context.Context) (any, error) {
			key := KeyOf("c-2")
			return layer.MemoryDriver().ListSubject(ctx, memwire.Subject{
				Tenant: key.Tenant, SubjectKind: key.SubjectKind, SubjectDigest: key.SubjectDigest,
			})
		}},
		{"knowledge words search", func(ctx context.Context) (any, error) {
			return knowledge.Search(ctx, layer.KnowledgeDriver(), knowledge.Query{Set: Set, Question: question})
		}},
		{"knowledge words search of the layer", func(ctx context.Context) (any, error) {
			return layer.SearchWords(ctx, Words(question))
		}},
		{"knowledge rank", func(ctx context.Context) (any, error) {
			found, err := s.Knowledge.SearchWords(ctx, Words(question))
			return rank.Combine(rank.Rank(question, found), found), err
		}},
		{"subject:show", func(ctx context.Context) (any, error) { return show(ctx, layer, "c-2") }},
		{"a built-in tool", func(ctx context.Context) (any, error) { return toolAnswer(ctx, layer) }},
	}
	if !Meaning(s.Knowledge) {
		t.Log("the knowledge store searches by words only, so meaning search is proven where the store has it")
		return paths
	}
	return append(paths, readPath{"knowledge meaning search", meaningSearch(layer, question)})
}

func meaningSearch(layer *hooks.Hooked, question string) func(ctx context.Context) (any, error) {
	return func(ctx context.Context) (any, error) {
		return knowledge.Search(ctx, layer.KnowledgeDriver(), knowledge.Query{
			Set: Set, Question: question, Vector: []float64{1, 0.5, 0.25}, Model: Model,
		})
	}
}

func recall(ctx context.Context, layer *hooks.Hooked, id string) (any, error) {
	step := &plan.Step{
		ID: Notes, Kind: plan.KindMemory, Memory: Notes, Verb: plan.VerbRecall, SubjectKind: Customer,
		Shape: json.RawMessage(`{"type":"object","properties":{"lastTopic":{"type":"string"}}}`),
	}
	store := &memorystep.Store{Driver: layer.MemoryDriver(), Name: Driver, Key: Key(), Real: true}
	outcome, err := memorystep.Run(ctx, store, memorystep.Line{
		Step: step, Subject: id, Writer: memory.Writer{Now: Now(), Run: AgentRun, Agent: Agent},
	})
	return outcome.Output, err
}

func show(ctx context.Context, layer *hooks.Hooked, id string) (any, error) {
	service := &subjects.Service{
		Store:  storememory.New(),
		Memory: &memorystep.Store{Driver: layer.MemoryDriver(), Name: Driver, Key: Key(), Real: true},
		Now:    Now,
	}
	return service.Show(ctx, subjects.Asked{Kind: Customer, ID: id})
}

func toolAnswer(ctx context.Context, layer *hooks.Hooked) (any, error) {
	registry := builtin.New()
	err := registry.Register(builtin.Tool{
		Name: "notes.read", Access: builtin.AccessRead, Description: "reads a customer's notes and the policies",
		Agents: []string{Momo}, Input: json.RawMessage(`{"type":"object"}`), Output: json.RawMessage(`{}`),
		Run: func(ctx context.Context, _ builtin.Caller, _ json.RawMessage) (any, error) {
			record, found, recordErr := layer.Get(ctx, KeyOf("c-2"))
			passages, err := layer.SearchWords(ctx, Words("refunds forty manager"))
			return map[string]any{"record": record, "found": found, "passages": passages}, errors.Join(recordErr, err)
		},
	})
	caller := builtin.WithCaller(ctx, builtin.Caller{Tenant: memory.DefaultTenant, Agent: Momo, Run: "run_momo"})
	answer, callErr := registry.Call(caller, registry.Tools()[0], map[string]any{})
	return answer, errors.Join(err, callErr)
}
