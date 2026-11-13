package plan_test

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

func coveragePlan(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../../../packages/contract/examples/coverage/plan.json")
	if err != nil {
		t.Fatalf("reading the coverage plan: %v", err)
	}
	return data
}

func decodeCoverage(t *testing.T) *plan.Plan {
	t.Helper()
	data := coveragePlan(t)
	if err := plan.Validate(data); err != nil {
		t.Fatalf("validating: %v", err)
	}
	p, err := plan.Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatalf("decoding: %v", err)
	}
	return p
}

func TestFr2TheCoveragePlanDecodesItsMemorySteps(t *testing.T) {
	p := decodeCoverage(t)
	notes := findStep(t, p, "notes")
	if notes.Kind != plan.KindMemory || notes.Verb != plan.VerbRecall || notes.SubjectKind != "customer" {
		t.Errorf("the recall step: got %+v", notes)
	}
	if !slices.Equal(notes.AboutReads, []string{"input.card"}) || notes.KeepDays != 365 || notes.MaxKb != 2 {
		t.Errorf("the recall step reads and limits: got %v, %d, %d", notes.AboutReads, notes.KeepDays, notes.MaxKb)
	}
	note := findStep(t, p, "note")
	if !slices.Equal(note.Increment, []string{"contacts"}) || !slices.Equal(note.Append, []string{"topics"}) {
		t.Errorf("the remember step: got %+v", note)
	}
	if findStep(t, p, "forgetNotes").Verb != plan.VerbForget {
		t.Error("the forget step must carry its verb")
	}
}

func TestFr2TheCoveragePlanDecodesItsKnowledgeStep(t *testing.T) {
	search := findStep(t, decodeCoverage(t), "policies")
	if search.Kind != plan.KindKnowledge || search.Verb != plan.VerbSearch || search.Set != "policies" {
		t.Errorf("the search step: got %+v", search)
	}
	want := []plan.KnowledgeSource{
		{Kind: plan.SourceFolder, Location: "knowledge/policies", DataClass: "internal"},
		{Kind: plan.SourceConnection, Location: "Policies", Connection: "drive"},
	}
	if !slices.Equal(search.Sources, want) {
		t.Errorf("the search sources: got %+v", search.Sources)
	}
}

func TestFr2TheSchemaRefusesAMemoryVerbOrAKnowledgeVerbItDoesNotHave(t *testing.T) {
	for _, step := range []string{
		`{"id":"m","kind":"memory","memory":"notes","verb":"update"}`,
		`{"id":"m","kind":"memory","memory":"Notes","verb":"recall"}`,
		`{"id":"k","kind":"knowledge","set":"faq","verb":"write","forReads":[]}`,
		`{"id":"k","kind":"knowledge","set":"faq","verb":"search"}`,
		`{"id":"k","kind":"knowledge","set":"faq","verb":"search","forReads":[],"sources":[{"kind":"web","location":"x"}]}`,
	} {
		if err := plan.Validate([]byte(planWith(step))); err == nil {
			t.Errorf("%s: want a refusal", step)
		}
	}
}

func TestAc82TheReaderRefusesAStepKindTheContractDoesNotHave(t *testing.T) {
	_, err := plan.Decode(strings.NewReader(planWith(`{"id":"x","kind":"teleport"}`)))
	if !errors.Is(err, plan.ErrKind) {
		t.Fatalf("got %v, want ErrKind", err)
	}
	if want := `step x is of kind "teleport"`; !strings.Contains(err.Error(), want) {
		t.Errorf("got %q, want it to name %q", err, want)
	}
	nested := planWith(`{"id":"g","kind":"sequence","steps":[{"id":"y","kind":"remember"}]}`)
	if _, err := plan.Decode(strings.NewReader(nested)); err == nil || !strings.Contains(err.Error(), "step g.y") {
		t.Errorf("a nested unknown kind must be refused with its path, got %v", err)
	}
}
