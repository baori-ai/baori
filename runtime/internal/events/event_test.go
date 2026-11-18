package events_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema/schematest"
)

func eventSchema(t *testing.T) *schematest.Events {
	t.Helper()
	root := os.DirFS("../../../packages/contract/schema")
	eventsDoc, err := fs.ReadFile(root, "events.json")
	if err != nil {
		t.Fatalf("reading events.json: %v", err)
	}
	planDoc, err := fs.ReadFile(root, "plan.json")
	if err != nil {
		t.Fatalf("reading plan.json: %v", err)
	}
	s, err := schematest.CompileEvents(eventsDoc, planDoc)
	if err != nil {
		t.Fatalf("compiling events.json: %v", err)
	}
	return s
}

type shape struct {
	name  string
	event events.Event
}

func runShapes() []shape {
	step := &events.StepRef{ID: "a", Path: "a", Kind: plan.KindCode, Title: "A", Attempt: 1}
	cost := &events.Cost{Money: &plan.Money{Amount: 0.1, Currency: "EUR"}, TokensIn: 1, TokensOut: 2, Cached: true}
	return []shape{
		{"run started", events.Event{
			Type: events.TypeRunStarted, ThreadID: "t", Agent: "a", Version: "1.0.0", Mode: "fakes",
			Actor: &events.Actor{Kind: events.ActorKey, Name: "desk"},
		}},
		{"run finished", events.Event{
			Type: events.TypeRunFinished, Outcome: events.OutcomeStopped, StoppedBy: step, Cost: cost, Result: map[string]any{},
		}},
		{"run error", events.Event{Type: events.TypeRunError, Message: "m", Code: "c", Step: step}},
		{"step started", events.Event{
			Type: events.TypeStepStarted, StepName: "a", Step: step, Input: 1, Reads: []string{"x"}, ReadsPartial: true,
		}},
		{"step finished", events.Event{
			Type: events.TypeStepFinished, StepName: "a", Step: step, Status: events.StatusDone,
			Output: 1, DurationMs: events.Millis(time.Second), Cost: cost, Untrusted: true, Error: "e",
		}},
	}
}

func toolShapes() []shape {
	step := &events.StepRef{ID: "a", Path: "a", Kind: plan.KindTool}
	return []shape{
		{"tool start", events.Event{
			Type: events.TypeToolCallStart, ToolCallID: "i", ToolCallName: "n", Step: step, Service: "s", Access: "read",
		}},
		{"tool args", events.Event{Type: events.TypeToolCallArgs, ToolCallID: "i", Delta: "{}"}},
		{"tool end", events.Event{Type: events.TypeToolCallEnd, ToolCallID: "i"}},
		{"tool result", events.Event{
			Type: events.TypeToolCallResult, ToolCallID: "i", MessageID: "m", Content: "{}", Role: "tool",
		}},
		{"custom", events.Custom(events.NameWriteReconciled, map[string]any{
			keyStep: step, "operationId": "op", "outcome": "done", "resolvedBy": "person",
		})},
	}
}

const (
	keyStep    = "step"
	policies   = "policies"
	memoryStep = "notes"
)

func memoryShapes() []shape {
	digest := "hmac-sha256:" + strings.Repeat("3c", 32)
	memory := &events.StepRef{ID: memoryStep, Path: memoryStep, Kind: plan.KindMemory}
	search := &events.StepRef{ID: policies, Path: policies, Kind: plan.KindKnowledge}
	value := func(verb string) map[string]any {
		return map[string]any{
			keyStep: memory, "memory": "customer-notes", "verb": verb, "subjectKind": "customer",
			"subjectDigest": digest, "fields": []string{"contacts"}, "wouldRemember": true,
		}
	}
	passage := map[string]any{"id": "Returns > Worn shoes", "version": "v1", "source": "knowledge/policies/returns.md"}
	return []shape{
		{"memory recalled", events.Custom(events.NameMemoryRecalled, value(plan.VerbRecall))},
		{"memory remembered", events.Custom(events.NameMemoryRemembered, value(plan.VerbRemember))},
		{"memory forgotten", events.Custom(events.NameMemoryForgotten, value(plan.VerbForget))},
		{"knowledge searched", events.Custom(events.NameKnowledgeSearched, map[string]any{
			keyStep: search, "set": policies, "passages": []any{passage},
		})},
		{"knowledge synced", events.Custom(events.NameKnowledgeSynced, map[string]any{
			"set": policies, "documents": 5, "passages": 17,
		})},
	}
}

func TestEveryEventShapeValidatesAgainstTheContract(t *testing.T) {
	s := eventSchema(t)
	for _, tc := range slices.Concat(runShapes(), toolShapes(), memoryShapes()) {
		t.Run(tc.name, func(t *testing.T) {
			event := tc.event
			event.Timestamp = events.Stamp{Time: time.UnixMilli(5)}
			event.RunID = "run"
			event.Seq = 1
			event.Trace = &events.Trace{TraceID: strings.Repeat("a", 32), SpanID: strings.Repeat("b", 16)}
			data, err := json.Marshal(event)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var decoded any
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got := s.Validate(decoded); len(got) != 0 {
				t.Errorf("%s: got problems %v, want none", data, got)
			}
		})
	}
}

func TestTimestampTravelsAsWholeMilliseconds(t *testing.T) {
	stamp := events.Stamp{Time: time.UnixMilli(1793714400000)}
	data, err := json.Marshal(events.Event{Type: events.TypeCustom, Timestamp: stamp})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(data), `"timestamp":1793714400000`) {
		t.Errorf("got %s, want the timestamp as an integer", data)
	}
	var back events.Event
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got, want := back.Timestamp.UnixMilli(), int64(1793714400000); got != want {
		t.Errorf("got %d, want %d", got, want)
	}
}

func TestATimestampThatIsNotANumberIsRefused(t *testing.T) {
	var event events.Event
	if err := json.Unmarshal([]byte(`{"timestamp":"soon"}`), &event); err == nil {
		t.Errorf("got no error, want one")
	}
}

func TestAnEmptyActorReadsAsNone(t *testing.T) {
	if got := (events.Actor{}).OrNone(); got.Kind != events.ActorNone {
		t.Errorf("got %+v, want none", got)
	}
	key := events.Actor{Kind: events.ActorKey, Name: "desk"}
	if key.OrNone() != key {
		t.Error("a set actor changed")
	}
}

func TestACostCountsEveryTokenAgainstATokenBudgetAndNoCostCountsNone(t *testing.T) {
	cost := &events.Cost{TokensIn: 10, TokensOut: 5, CacheWriteTokens: 3, CacheReadTokens: 2}
	if got := cost.Tokens(); got != 20 {
		t.Errorf("tokens %d, want 20", got)
	}
	var none *events.Cost
	if got := none.Tokens(); got != 0 {
		t.Errorf("no cost counts %d tokens, want 0", got)
	}
}

func TestFr4AMemoryEventWithASubjectIDIsRefusedByTheContract(t *testing.T) {
	s := eventSchema(t)
	for _, tc := range memoryShapes() {
		event := tc.event
		event.Timestamp = events.Stamp{Time: time.UnixMilli(5)}
		event.RunID = "run"
		value := map[string]any{"subjectId": "c-42"}
		for key, field := range event.Value {
			value[key] = field
		}
		event.Value = value
		data, err := json.Marshal(event)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var decoded any
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got := s.Validate(decoded); len(got) == 0 {
			t.Errorf("%s: a subject id must be refused", tc.name)
		}
	}
}

func TestADurationReadBackFromItsJSONKeepsItsMilliseconds(t *testing.T) {
	var read events.Event
	if err := json.Unmarshal([]byte(`{"type":"STEP_FINISHED","durationMs":2000}`), &read); err != nil {
		t.Fatalf("reading: %v", err)
	}
	if time.Duration(read.DurationMs) != 2*time.Second {
		t.Fatalf("read %s, want 2s", time.Duration(read.DurationMs))
	}
	if err := json.Unmarshal([]byte(`{"durationMs":"soon"}`), &read); err == nil ||
		!strings.Contains(err.Error(), "whole milliseconds") {
		t.Fatalf("a duration that is not a number gave %v", err)
	}
}

func TestAC6OnlyAPersonHasASubjectAndItCarriesTheActorKind(t *testing.T) {
	const name = "ann"
	person := events.Actor{Kind: events.ActorKey, Name: name}
	if person.Person() != name || person.Subject() != "api-key:ann" || events.SubjectName(person.Subject()) != name {
		t.Fatalf("a person gave %q and %q", person.Person(), person.Subject())
	}
	for _, other := range []events.Actor{{Kind: events.ActorSystem, Name: name}, {Kind: events.ActorDev}, {}} {
		if other.Person() != "" || other.Subject() != "" {
			t.Fatalf("%+v must have no person", other)
		}
	}
	if events.SubjectName("installation") != "installation" {
		t.Fatal("a fixed actor is shown as it is")
	}
}

// signedInName is a person signed in through the shop issuer.
const signedInName = "shop#00u-sara"

func TestAC23ASignedInPersonAndAClientCarryingItShareOneSubjectByIssuerAndSubject(t *testing.T) {
	user := events.Actor{Kind: events.ActorUser, Name: signedInName}
	client := events.Actor{Kind: events.ActorClient, Name: signedInName, Client: "desk-app"}
	if user.Subject() != "user:shop#00u-sara" || client.Subject() != user.Subject() {
		t.Errorf("got %q and %q, want one subject", user.Subject(), client.Subject())
	}
	if events.SubjectName(user.Subject()) != signedInName || client.Person() != signedInName {
		t.Errorf("got %q", events.SubjectName(user.Subject()))
	}
}
