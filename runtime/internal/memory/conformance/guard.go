package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/subjects"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

const (
	recall   = plan.VerbRecall
	remember = plan.VerbRemember
	c42      = "c-42"
	runID    = "run_1"
)

const guardShape = `{"type":"object","properties":{"lastTopic":{"type":"string","maxLength":2000},` +
	`"contacts":{"type":"number","default":0},"email":{"type":"string","dataClass":"personal"},` +
	`"topics":{"type":"array","items":{"type":"string"},"maxItems":2,"default":[]}}}`

func lineOf(verb, op string) memorystep.Line {
	return memorystep.Line{
		Step: &plan.Step{
			ID: notes, Kind: plan.KindMemory, Memory: notes, Verb: verb, SubjectKind: kind,
			Shape: json.RawMessage(guardShape), MaxKb: 1,
		},
		Subject: c42, Op: op, With: map[string]any{},
		Writer: memory.Writer{Now: noonOf(), Run: runID, Agent: agentName},
	}
}

func run(t suite.T, s *memorystep.Store, line memorystep.Line) memorystep.Outcome {
	t.Helper()
	outcome, err := memorystep.Run(context.Background(), s, line)
	if err != nil {
		t.Fatalf("%s: %v", line.Step.Verb, err)
	}
	return outcome
}

func recalled(t suite.T, s *memorystep.Store) memorystep.Outcome {
	t.Helper()
	return run(t, s, lineOf(recall, ""))
}

// Guard runs the ten guard checks against a driver, the fake in this run.
func Guard(t *testing.T, fresh func() wire.Driver) {
	t.Helper()
	guardAll(suite.Of(t), fresh)
}

func guardAll(t suite.T, fresh func() wire.Driver) {
	t.Helper()
	g := func(t suite.T) *memorystep.Store {
		t.Helper()
		return storeOver(t, fresh(), false)
	}
	t.Run("1 increment counts once when the write is retried", func(t suite.T) { incrementOnce(t, g(t)) })
	t.Run("2 append stops at the shape's maximum and each item carries the guard's date", func(t suite.T) {
		appendCapped(t, g(t))
	})
	t.Run("3 a write past the size cap is refused, not cut short", func(t suite.T) { pastCap(t, g(t)) })
	t.Run("4 a subject named from an untrusted value is refused", func(t suite.T) { untrustedSubject(t, g(t)) })
	t.Run("5 a field written from untrusted input comes back untrusted in a later run", func(t suite.T) {
		untrustedField(t, g(t))
	})
	t.Run("6 a subject with the do-not-remember marker is not written", func(t suite.T) { marked(t, g(t)) })
	t.Run("7 a fakes, replay or test run writes nothing to the real store", func(t suite.T) {
		nothingReal(t, fresh())
	})
	t.Run("8 no event carries a subject id", func(t suite.T) { noSubjectID(t, g(t)) })
	t.Run("9 erase removes the subject's records and the stored content of the runs that touched it",
		func(t suite.T) { erased(t, g(t)) })
	t.Run("10 a shape that renames or retypes a field stops the build", func(t suite.T) {
		t.Skip("proven at build by the AC-22, memory guard 10 tests of packages/baori/test/compile-memory-shape.test.ts")
	})
}

func incrementOnce(t suite.T, s *memorystep.Store) {
	t.Helper()
	line := lineOf(remember, "op-1")
	line.Step.Increment = []string{"contacts"}
	run(t, s, line)
	run(t, s, line)
	if got := recalled(t, s).Output["contacts"]; got != 1.0 {
		t.Fatalf("contacts is %v after a retried increment, want 1", got)
	}
}

func appendCapped(t suite.T, s *memorystep.Store) {
	t.Helper()
	for i, topic := range []string{"a", "b", "c"} {
		line := lineOf(remember, "op-"+topic)
		line.Step.Append = []string{"topics"}
		line.With = map[string]any{"topics": []any{topic}}
		line.Writer.Now = noonOf().Add(time.Duration(i) * time.Hour)
		run(t, s, line)
	}
	record, _, _ := s.Driver.Get(context.Background(), memory.KeyOf(notes, kind, memorytest.Digest(t, s.Key, kind, c42)))
	dates := record.Body.Envelope.Dates["topics"]
	if got := recalled(t, s).Output["topics"]; !reflect.DeepEqual(got, []any{"a", "b"}) || len(dates) != 2 ||
		!dates[1].Equal(noonOf().Add(time.Hour)) {
		t.Fatalf("topics %v dated %v", got, dates)
	}
}

func pastCap(t suite.T, s *memorystep.Store) {
	t.Helper()
	line := lineOf(remember, "op-1")
	line.With = map[string]any{topicField: strings.Repeat("x", 1500)}
	_, err := memorystep.Run(context.Background(), s, line)
	if err == nil {
		t.Fatal("a write past the cap was taken")
	}
	if got := recalled(t, s).Output[topicField]; got != nil {
		t.Fatalf("the refused write left %v", got)
	}
}

func untrustedSubject(t suite.T, s *memorystep.Store) {
	t.Helper()
	line := lineOf(recall, "")
	line.SubjectUntrusted, line.SubjectReads = true, []string{"input.body"}
	if _, err := memorystep.Run(context.Background(), s, line); !errors.Is(err, memory.ErrSubject) {
		t.Fatalf("got %v, want the ruling B refusal", err)
	}
}

func untrustedField(t suite.T, s *memorystep.Store) {
	t.Helper()
	line := lineOf(remember, "op-1")
	line.With = map[string]any{topicField: agentName}
	line.Untrusted = []string{topicField}
	line.Step.Increment = []string{"contacts"}
	run(t, s, line)
	if got := recalled(t, s).UntrustedFields; !reflect.DeepEqual(got, []string{topicField}) {
		t.Fatalf("untrusted fields %v, want lastTopic alone", got)
	}
}

func marked(t suite.T, s *memorystep.Store) {
	t.Helper()
	digest := memorytest.Digest(t, s.Key, kind, c42)
	subject := wire.Subject{Tenant: memory.DefaultTenant, SubjectKind: kind, SubjectDigest: digest}
	if err := memory.Mark(context.Background(), s.Driver, subject, noonOf()); err != nil {
		t.Fatal(err)
	}
	line := lineOf(remember, "op-1")
	line.With = map[string]any{topicField: agentName}
	if outcome := run(t, s, line); outcome.Value["marker"] != true {
		t.Fatalf("the remember said %v", outcome.Value)
	}
	if got := recalled(t, s).Output[topicField]; got != nil {
		t.Fatalf("a marked subject was written: %v", got)
	}
}

func nothingReal(t suite.T, session wire.Driver) {
	t.Helper()
	if session.Declare().Durable {
		t.Fatal("the session store of a fakes run declares itself durable")
	}
	s := storeOver(t, session, false)
	line := lineOf(remember, "op-1")
	line.With = map[string]any{topicField: agentName}
	if outcome := run(t, s, line); outcome.Value["wouldRemember"] != true || outcome.Value["store"] != s.Name {
		t.Fatalf("a fakes run said %v", outcome.Value)
	}
}

func noSubjectID(t suite.T, s *memorystep.Store) {
	t.Helper()
	line := lineOf(remember, "op-1")
	line.With = map[string]any{topicField: agentName, "email": "ann@example.com"}
	values := []map[string]any{run(t, s, line).Value, recalled(t, s).Value}
	data, _ := json.Marshal(values)
	if strings.Contains(string(data), c42) || !strings.Contains(string(data), memorytest.Digest(t, s.Key, kind, c42)) {
		t.Fatalf("the events carry %s", data)
	}
}

func erased(t suite.T, s *memorystep.Store) {
	t.Helper()
	runs := storememory.New()
	if err := runs.CreateRun(store.Run{ID: runID, Input: map[string]any{"customerId": c42}}); err != nil {
		t.Fatal(err)
	}
	started := events.Event{Type: events.TypeRunStarted, Input: map[string]any{"q": "x"}}
	if _, err := runs.AppendEvent(runID, started); err != nil {
		t.Fatal(err)
	}
	if err := runs.TagSubject(runID, kind+":"+memorytest.Digest(t, s.Key, kind, c42)); err != nil {
		t.Fatal(err)
	}
	line := lineOf(remember, "op-1")
	line.With = map[string]any{topicField: agentName}
	run(t, s, line)
	service := &subjects.Service{Store: runs, Memory: s}
	if _, err := service.Erase(context.Background(), subjects.Asked{Kind: kind, ID: c42}); err != nil {
		t.Fatal(err)
	}
	stored, _, _ := runs.LoadRun(runID)
	if got := recalled(t, s).Value["defaults"]; got != true || stored.Input != nil {
		t.Fatalf("after erase the record is back with defaults %v and the run keeps %v", got, stored.Input)
	}
}
