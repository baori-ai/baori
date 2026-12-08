package memorystep_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	notes    = "customer-notes"
	customer = "customer"
	c42      = "c-42"
	email    = "email"
	topic    = "lastTopic"
	contacts = "contacts"
	ann      = "ann@example.com"
	refund   = "refund"
)

const notesShape = `{"type":"object","properties":{"lastTopic":{"type":"string"},` +
	`"contacts":{"type":"number","default":0},"email":{"type":"string","dataClass":"personal"}}}`

var errDown = errors.New("the store is down")

func step(verb string) *plan.Step {
	return &plan.Step{
		ID: notes, Kind: plan.KindMemory, Memory: notes, Verb: verb, SubjectKind: customer,
		Shape: json.RawMessage(notesShape), Increment: incrementOf(verb),
	}
}

func incrementOf(verb string) []string {
	if verb == plan.VerbRemember {
		return []string{contacts}
	}
	return nil
}

func storeOn(t *testing.T, driver wire.Driver, isReal bool) *memorystep.Store {
	t.Helper()
	key, err := memory.SessionKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := memory.NewSealer(key, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &memorystep.Store{Driver: driver, Name: fake.Name, Key: key, Sealer: sealer, Real: isReal}
}

func line(verb, op string) memorystep.Line {
	return memorystep.Line{
		Step: step(verb), Subject: c42, Op: op,
		With:   map[string]any{topic: refund, email: ann},
		Writer: memory.Writer{Now: time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC), Run: "run_1", Agent: refund},
	}
}

func run(t *testing.T, store *memorystep.Store, given memorystep.Line) memorystep.Outcome {
	t.Helper()
	outcome, err := memorystep.Run(context.Background(), store, given)
	if err != nil {
		t.Fatalf("%s: %v", given.Step.Verb, err)
	}
	return outcome
}

func TestMemoryGuard4ASubjectReadFromAnUntrustedValueIsRefusedBeforeTheStore(t *testing.T) {
	driver := fake.New()
	given := line(plan.VerbRecall, "")
	given.SubjectUntrusted, given.SubjectReads = true, []string{"input.body"}
	_, err := memorystep.Run(context.Background(), storeOn(t, driver, false), given)
	if !errors.Is(err, memory.ErrSubject) || !strings.Contains(err.Error(), "reads input.body, which is untrusted") {
		t.Fatalf("got %v", err)
	}
	given.Subject = map[string]any{"id": c42}
	given.SubjectUntrusted = false
	_, err = memorystep.Run(context.Background(), storeOn(t, driver, false), given)
	if !errors.Is(err, memory.ErrSubject) {
		t.Fatalf("an object named the subject: %v", err)
	}
}

func TestMemoryGuard7AFakesReplayOrTestRunSaysWouldRemember(t *testing.T) {
	driver := fake.New()
	for _, isReal := range []bool{false, true} {
		value := run(t, storeOn(t, driver, isReal), line(plan.VerbRemember, "op-1")).Value
		if _, would := value["wouldRemember"]; would == isReal {
			t.Fatalf("a store real %v gave %v", isReal, value)
		}
	}
}

func TestMemoryGuard8EventsCarryTheDigestAndNeverTheSubjectIDOrAPersonalValue(t *testing.T) {
	store := storeOn(t, fake.New(), false)
	remembered := run(t, store, line(plan.VerbRemember, "op-1"))
	recalled := run(t, store, line(plan.VerbRecall, ""))
	for _, outcome := range []memorystep.Outcome{remembered, recalled} {
		data, _ := json.Marshal(outcome.Value)
		if strings.Contains(string(data), c42) || strings.Contains(string(data), ann) ||
			outcome.Value["subjectDigest"] != memorytest.Digest(t, store.Key, customer, c42) {
			t.Fatalf("%s carries %s", outcome.Event, data)
		}
	}
	want := map[string]any{contacts: 1.0, topic: refund, email: ann}
	if !reflect.DeepEqual(recalled.Output, want) || recalled.Value["lastWritten"] == nil {
		t.Fatalf("recalled %v, %v", recalled.Output, recalled.Value)
	}
	if shown := memorystep.Shown(step(plan.VerbRecall), recalled.Output); !reflect.DeepEqual(shown,
		map[string]any{contacts: 1.0, topic: refund}) {
		t.Fatalf("an event would show %v", shown)
	}
}

func TestMemoryRuleCTheDriverNeverHoldsAPersonalFieldInClearAndAChangedKeyKeepsTheRecord(t *testing.T) {
	driver := fake.New()
	store := storeOn(t, driver, false)
	run(t, store, line(plan.VerbRemember, "op-1"))
	key := memory.KeyOf(notes, customer, memorytest.Digest(t, store.Key, customer, c42))
	stored, _, _ := driver.Get(context.Background(), key)
	data, _ := json.Marshal(stored)
	if strings.Contains(string(data), ann) || stored.Expires == nil {
		t.Fatalf("the driver holds %s", data)
	}
	other := storeOn(t, driver, false)
	other.Key = store.Key
	for _, verb := range []string{plan.VerbRecall, plan.VerbRemember} {
		_, err := memorystep.Run(context.Background(), other, line(verb, "op-2"))
		if !errors.Is(err, memory.ErrKey) {
			t.Fatalf("%s under a changed key gave %v", verb, err)
		}
	}
	if kept, _, _ := driver.Get(context.Background(), key); kept.Version != stored.Version {
		t.Fatalf("the record was overwritten: %+v", kept)
	}
}

func TestMemoryRecallOfASubjectSeenForTheFirstTimeGivesTheDefaults(t *testing.T) {
	outcome := run(t, storeOn(t, fake.New(), false), line(plan.VerbRecall, ""))
	if !reflect.DeepEqual(outcome.Output, map[string]any{contacts: 0.0}) || outcome.Value["defaults"] != true ||
		len(outcome.UntrustedFields) > 0 {
		t.Fatalf("got %+v", outcome)
	}
}

func TestMemoryGuard5AFieldRememberedFromUntrustedInputRecallsUntrusted(t *testing.T) {
	store := storeOn(t, fake.New(), false)
	given := line(plan.VerbRemember, "op-1")
	given.Untrusted = []string{topic}
	run(t, store, given)
	recalled := run(t, store, line(plan.VerbRecall, ""))
	want := []string{topic}
	if !reflect.DeepEqual(recalled.UntrustedFields, want) || !reflect.DeepEqual(recalled.Value["untrusted"], want) {
		t.Fatalf("got %+v", recalled)
	}
}

func TestMemoryForgetRemovesTheRecord(t *testing.T) {
	store := storeOn(t, fake.New(), false)
	run(t, store, line(plan.VerbRemember, "op-1"))
	if forgot := run(t, store, line(plan.VerbForget, "")); forgot.Event != "memory.forgotten" {
		t.Fatalf("got %+v", forgot)
	}
	if recalled := run(t, store, line(plan.VerbRecall, "")); recalled.Value["defaults"] != true {
		t.Fatalf("got %+v", recalled)
	}
}

func TestMemoryAMemoryWithNoSubjectKeepsOneRecord(t *testing.T) {
	store := storeOn(t, fake.New(), false)
	given := line(plan.VerbRemember, "op-1")
	given.Step.SubjectKind, given.Step.Shape = "", nil
	given.With = map[string]any{topic: "x"}
	outcome := run(t, store, given)
	if _, named := outcome.Value["subjectDigest"]; named || outcome.Value["keepDays"] != nil {
		t.Fatalf("got %+v", outcome.Value)
	}
}
