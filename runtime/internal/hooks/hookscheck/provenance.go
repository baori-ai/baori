package hookscheck

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/memory"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Stamps stores an agent's write through a memory step, a person's correction on the console and a learned write,
// and reads each envelope back from the store: origin run, origin person with who wrote it, and origin learned with
// its lesson, evidence and approver. A learned write without its evidence is refused, and an agent writing over a
// learned entry makes it an agent's again.
func Stamps(t *testing.T, h Harness) {
	t.Helper()
	s := h.Fresh(t)
	layer := Layer(s)
	stampsEachOrigin(t, s, layer)
	refusesUnsaid(t, layer)
	must(t, remember(context.Background(), layer.MemoryDriver(), "c-learned"))
	stamp := envelopeOf(t, s, "c-learned")
	want(t, blockOf(stamp).Origin == string(hooks.OriginRun),
		"an agent's write over a learned entry still claims %+v", stamp.Learning)
}

func stampsEachOrigin(t *testing.T, s Stores, layer *hooks.Hooked) {
	t.Helper()
	must(t, remember(context.Background(), layer.MemoryDriver(), "c-run"))
	stamp := envelopeOf(t, s, "c-run")
	want(t, blockOf(stamp).Origin == string(hooks.OriginRun) && hooks.Readable(stamp.Learning) && stamp.Run == AgentRun,
		"an agent's write carries %+v", stamp)
	person := hooks.Provenance{Origin: hooks.OriginPerson, WrittenBy: Approver}
	put(t, layer, "c-person", 0, "corrected", person)
	stamp = envelopeOf(t, s, "c-person")
	want(t, blockOf(stamp).Origin == string(hooks.OriginPerson) && stamp.WrittenBy == Approver &&
		blockOf(stamp).EntryVersion == 1, "a person's correction carries %+v", stamp)
	put(t, layer, "c-learned", 0, "learned", Learned(hooks.StateApproved))
	stampsLearned(t, envelopeOf(t, s, "c-learned"))
}

func stampsLearned(t *testing.T, stamp memwire.Envelope) {
	t.Helper()
	l := blockOf(stamp)
	want(t, l.Origin == string(hooks.OriginLearned) && l.Lesson == Lesson && l.ApprovedBy == Approver &&
		slices.Equal(l.Evidence, Learned("").Evidence) && stamp.WrittenBy == "", "a learned write carries %+v", stamp)
}

func refusesUnsaid(t *testing.T, layer *hooks.Hooked) {
	t.Helper()
	refusals := []hooks.Provenance{
		{Origin: hooks.OriginLearned, Lesson: Lesson, ApprovedBy: Approver},
		{Origin: hooks.OriginPerson},
		{Origin: "guess"},
		{Origin: hooks.OriginRun, State: "half"},
	}
	for _, p := range refusals {
		_, err := layer.Put(context.Background(), memwire.Put{Key: KeyOf("c-refused"), Body: Body("refused")}, p)
		want(t, errors.Is(err, hooks.ErrProvenance), "the provenance %+v gave %v, want ErrProvenance", p, err)
	}
}

func remember(ctx context.Context, driver memwire.Driver, id string) error {
	step := &plan.Step{
		ID: Notes, Kind: plan.KindMemory, Memory: Notes, Verb: plan.VerbRemember, SubjectKind: Customer,
		Shape: json.RawMessage(`{"type":"object","properties":{"lastTopic":{"type":"string"}}}`),
	}
	store := &memorystep.Store{Driver: driver, Name: Driver, Key: Key(), Real: true}
	_, err := memorystep.Run(ctx, store, memorystep.Line{
		Step: step, Subject: id, With: map[string]any{"lastTopic": Agent}, Op: "op-" + id,
		Writer: memory.Writer{Now: Now(), Run: AgentRun, Agent: Agent, AgentVersion: "1.0.0"},
	})
	return err
}

func envelopeOf(t *testing.T, s Stores, id string) memwire.Envelope {
	t.Helper()
	record, found, err := s.Memory.Get(context.Background(), KeyOf(id))
	must(t, err)
	want(t, found, "the record of %s is not in the store", id)
	return record.Body.Envelope
}

// blockOf is an envelope's learning block, empty when it has none.
func blockOf(envelope memwire.Envelope) memwire.Learning {
	if envelope.Learning == nil {
		return memwire.Learning{}
	}
	return *envelope.Learning
}
