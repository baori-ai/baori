package hidden_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/hidden"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	secret = "subject-key"
	cust   = "cust-1042"
	name   = "name"
)

func notesPlan() *plan.Plan {
	recall := plan.Step{
		Kind: plan.KindMemory, SubjectKind: "customer", AboutReads: []string{"input.customerId", "order"},
	}
	search := plan.Step{Kind: plan.KindKnowledge, SubjectKind: "order", AboutReads: []string{"order.id"}}
	nested := plan.Step{Kind: plan.KindAgent, Plan: &plan.Plan{Steps: []plan.Step{search}}}
	return &plan.Plan{Steps: []plan.Step{{Kind: plan.KindSequence, Steps: []plan.Step{recall, nested}}}}
}

func TestTheRunInputSubjectIsShownAsItsDigestInEveryPartOfAnEvent(t *testing.T) {
	set := hidden.New(notesPlan(), []byte(secret), map[string]any{"customerId": cust})
	digest := memorytest.Digest(t, []byte(secret), "customer", cust)
	got := set.Event(events.Event{
		Input: map[string]any{"id": cust}, Output: []any{cust}, Result: cust,
		Value: map[string]any{"who": cust}, Error: "no notes for " + cust, Message: cust,
		Content: "about " + cust, Delta: cust,
	})
	for _, text := range []string{
		got.Input.(map[string]any)["id"].(string), got.Output.([]any)[0].(string), got.Result.(string),
		got.Value["who"].(string), got.Error, got.Message, got.Content, got.Delta,
	} {
		if !strings.Contains(text, digest) || strings.Contains(text, cust) {
			t.Errorf("a part of the event carries %q, want the digest only", text)
		}
	}
}

func TestAWholeNumberSubjectIsHiddenAndOtherValuesPassUnchanged(t *testing.T) {
	set := hidden.New(notesPlan(), []byte(secret), nil)
	set.Learn("order", map[string]any{"id": float64(77123)})
	set.Learn("other", "cust-9")
	set.Add("customer", map[string]any{"not": "an id"})
	digest := memorytest.Digest(t, []byte(secret), "order", "77123")
	got := set.Event(events.Event{Output: map[string]any{
		"id": float64(77123), "half": 1.5, "other": float64(5), "ok": true, "none": nil,
		"typed": struct{ ID string }{ID: "77123"}, "odd": make(chan int),
	}})
	out := got.Output.(map[string]any)
	if out["id"] != digest || out["half"] != 1.5 || out["other"] != float64(5) || out["ok"] != true {
		t.Errorf("the numbers and plain values: got %v", out)
	}
	if out["typed"].(map[string]any)["ID"] != digest {
		t.Errorf("a typed value is read as JSON and hidden: got %v", out["typed"])
	}
	if _, kept := out["odd"].(chan int); !kept {
		t.Errorf("a value JSON cannot read is passed unchanged: got %T", out["odd"])
	}
}

func TestAShortIdIsHiddenAloneButNotInsideALongerWord(t *testing.T) {
	set := hidden.New(notesPlan(), []byte(secret), nil)
	set.Add("customer", "c42")
	set.Add("customer", "c42")
	digest := memorytest.Digest(t, []byte(secret), "customer", "c42")
	got := set.Event(events.Event{Result: "c42", Error: "abc42 failed"})
	if got.Result != digest || got.Error != "abc42 failed" {
		t.Errorf("got %v and %q", got.Result, got.Error)
	}
}

func TestWithNoKeyTheSubjectIsShownAsItsKindOnly(t *testing.T) {
	set := hidden.New(notesPlan(), nil, map[string]any{"customerId": cust})
	if got := set.Text("seen " + cust); got != "seen hidden:customer" {
		t.Errorf("got %q", got)
	}
}

func TestASetWithNothingToHideOrNoSetAtAllChangesNothing(t *testing.T) {
	event := events.Event{Error: cust}
	if got := hidden.New(&plan.Plan{}, []byte(secret), nil).Event(event); got.Error != cust {
		t.Errorf("an empty set changed the event: %q", got.Error)
	}
	var none *hidden.Set
	none.Learn(plan.InputRoot, cust)
	none.Add("customer", cust)
	if got := none.Text(cust); got != cust {
		t.Errorf("no set changed the text: %q", got)
	}
}

func TestAc60APersonalValueAMemoryLineRecallsOrRemembersIsHiddenInEveryLaterEventAndLogLine(t *testing.T) {
	shape := []byte(`{"type":"object","properties":{"name":{"type":"string","dataClass":"personal"},` +
		`"lastTopic":{"type":"string"}}}`)
	kept := &plan.Plan{Steps: []plan.Step{
		{ID: "notes", Kind: plan.KindMemory, Shape: shape},
		{ID: "rememberNotes", Kind: plan.KindMemory, Shape: shape},
	}}
	set := hidden.New(kept, []byte(secret), nil)
	set.Kept("notes", map[string]any{name: "Saskia Verhoeven", "lastTopic": "refund"})
	set.Kept("rememberNotes", map[string]any{name: "Joris Bakker"})
	got := set.Event(events.Event{
		Input: map[string]any{name: "Saskia Verhoeven", "topic": "refund"}, Content: "Hi Joris Bakker",
	})
	expectText(t, got.Input.(map[string]any)[name].(string), "hidden:personal")
	expectText(t, got.Input.(map[string]any)["topic"].(string), "refund")
	expectText(t, got.Content, "Hi hidden:personal")
	expectText(t, set.Text("draft for Saskia Verhoeven failed"), "draft for hidden:personal failed")
	set.Kept("other", map[string]any{name: "Nadia"})
	expectText(t, set.Text("Nadia"), "Nadia")
}

func expectText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAnIdThatIsThePrefixOfAnotherIsReplacedLongestFirstOnEveryRun(t *testing.T) {
	short, long := "c-42", "c-421"
	want := memorytest.Digest(t, []byte(secret), "customer", long) + " and " +
		memorytest.Digest(t, []byte(secret), "customer", short)
	for range 50 {
		set := hidden.New(notesPlan(), []byte(secret), nil)
		set.Add("customer", short)
		set.Add("customer", long)
		if got := set.Text(long + " and " + short); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestAShortIdIsHiddenWhereItStandsAsAWholeTokenInASentence(t *testing.T) {
	set := hidden.New(notesPlan(), []byte(secret), nil)
	set.Add("customer", "42")
	digest := memorytest.Digest(t, []byte(secret), "customer", "42")
	got := set.Text("customer 42 asked, then 42. not 142, 42a or c-42")
	if got != "customer "+digest+" asked, then "+digest+". not 142, 42a or c-42" {
		t.Errorf("got %q", got)
	}
}
