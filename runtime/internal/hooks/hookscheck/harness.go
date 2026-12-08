// Package hookscheck holds the checks of the learning hooks layer that every store passes the same way: the embedded
// store, Postgres, the Data API store and the fakes. Each check opens fresh stores through a Harness, wraps them in
// the one hooks layer, and proves the layer over them: a waiting entry is unreadable on every read path, every write
// carries its origin, undo writes the previous version as a new one, a lost race leaves no undo target, and approval
// makes a waiting entry readable.
package hookscheck

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/memory"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Stores is one fresh set of stores under test: a memory driver, a knowledge driver and the entry versions.
type Stores struct {
	Memory    memwire.Driver
	Knowledge kwire.Driver
	Versions  hooks.Versions
}

// Harness opens fresh, empty stores for each check.
type Harness struct {
	Fresh func(t *testing.T) Stores
}

// The words of the checks.
const (
	Notes    = "customer-notes"
	Customer = "customer"
	Set      = "policies"
	Model    = "check-embed"
	Approver = "ops-lead"
	Lesson   = "L-01M80000000000000000000001"
	Canary   = "canary-waiting"
	Momo     = "momo"
	AgentRun = "run_agent"
	Agent    = "refund"
	Driver   = "hooked"
)

// Key is the memory key the checks digest subjects under.
func Key() []byte {
	return bytes.Repeat([]byte{7}, 32)
}

// Now is the checks' clock.
func Now() time.Time {
	return time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)
}

// Layer wraps fresh stores in the hooks layer.
func Layer(s Stores) *hooks.Hooked {
	return hooks.New(s.Memory, s.Knowledge, s.Versions, Now)
}

// KeyOf is the record key of the checks' memory about a customer. When the digest job refuses, the key carries the
// refusal's sentence in place of a digest, so no record the guard wrote matches it and the check that reads it fails.
func KeyOf(id string) memwire.Key {
	digest, err := memory.Digest(Key(), Customer, id)
	if err != nil {
		digest = "unavailable: " + err.Error()
	}
	return memory.KeyOf(Notes, Customer, digest)
}

// Learned is the provenance of a learned entry in the state given.
func Learned(state string) hooks.Provenance {
	return hooks.Provenance{
		Origin: hooks.OriginLearned, State: state, Lesson: Lesson, ApprovedBy: Approver,
		Evidence: []string{"three refunds failed the same way"}, Run: "run_momo", Agent: Momo,
	}
}

// Body is a memory body holding one topic.
func Body(topic string) memwire.Body {
	return memwire.Body{Fields: map[string]any{"lastTopic": topic}, Envelope: memwire.Envelope{Trust: map[string]string{}}}
}

// Document is a knowledge document of the checks' set holding one passage.
func Document(name, text string, meaning bool) kwire.Document {
	doc := kwire.Document{
		Set: Set, Source: "learned", Document: name, Version: "1",
		Passages: []kwire.Passage{{
			Text: text, Address: name, Document: name, Source: kwire.PassageSource{Name: name},
			DataClass: "internal", Date: Now(), Version: "1", Untrusted: true,
		}},
	}
	if meaning {
		doc.Vectors, doc.Model = [][]float64{{1, 0.5, 0.25}}, Model
	}
	return doc
}

// Meaning says whether a knowledge driver searches by meaning.
func Meaning(d kwire.Driver) bool {
	return d.Declare().Abilities.Meaning
}

// Words is a words search of the checks' set.
func Words(question string) kwire.Search {
	return kwire.Search{Tenant: knowledge.Tenant, Set: Set, Words: question, Limit: 20}
}

// Holds says whether an answer, as JSON, holds a text.
func Holds(t *testing.T, answer any, text string) bool {
	t.Helper()
	raw, err := json.Marshal(answer)
	must(t, err)
	return strings.Contains(string(raw), text)
}

// must stops a check at an error the rest cannot run past.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("the call failed: %v", err)
	}
}

// want reports a check that did not hold, carrying on with the rest.
func want(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf(format, args...)
	}
}

func put(t *testing.T, layer *hooks.Hooked, id string, expected int, topic string, p hooks.Provenance) {
	t.Helper()
	result, err := layer.Put(context.Background(), memwire.Put{Key: KeyOf(id), Expected: expected, Body: Body(topic)}, p)
	must(t, err)
	want(t, result.Outcome == memwire.OutcomeStored && result.Version == expected+1,
		"the put of %s over version %d gave %+v", topic, expected, result)
}

func storeDoc(t *testing.T, s Stores, layer *hooks.Hooked, name, text string, p hooks.Provenance) int {
	t.Helper()
	doc := Document(name, text, Meaning(s.Knowledge))
	version, err := layer.StoreLearned(context.Background(), knowledge.Tenant, doc, p)
	must(t, err)
	return version
}

func docRef(name string) hooks.EntryRef {
	return hooks.EntryRef{Tenant: knowledge.Tenant, Family: hooks.FamilyKnowledge, Set: Set, Entry: name}
}
