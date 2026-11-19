package knowledgestep_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge/atsource"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// asker stands for the guard's searcher: it gives the passages a source search matched, or fails.
type asker struct {
	asked int
	err   error
}

func (a *asker) Search(_ context.Context, _ *plan.Step, _ string) (atsource.Asked, error) {
	a.asked++
	passage := wire.Passage{Text: "Refunds take 14 days.", Address: "Refunds", Document: "doc-1", Untrusted: true}
	return atsource.Asked{Passages: []wire.Passage{passage}, Read: 1}, a.err
}

func atSource() knowledgestep.Line {
	set := policies()
	set.Search = plan.SearchSource
	return knowledgestep.Line{Step: set, Question: question}
}

func TestAC34ASetAskedAtTheSourceReadsWhatTheSearchMatchedNeverTheIndex(t *testing.T) {
	driver := fake.New()
	hook := &asker{}
	store := &knowledgestep.Store{Driver: driver, Name: fake.Name, Folders: shop(), AtSource: hook}
	outcome, err := knowledgestep.Run(context.Background(), store, atSource())
	if err != nil {
		t.Fatal(err)
	}
	if hook.asked != 1 || outcome.Value["search"] != plan.SearchSource || outcome.Value["read"] != 1 {
		t.Fatalf("got %+v after %d asks", outcome.Value, hook.asked)
	}
	if outcome.Synced != nil || len(outcome.Output) != 1 {
		t.Fatalf("the source was read whole into the index: %+v", outcome)
	}
	counted, _ := driver.Count(context.Background(), wire.Scope{Set: setName})
	if counted.Documents != 0 {
		t.Fatalf("the index holds %d documents, want none read in", counted.Documents)
	}
}

func TestAC34AQuestionAtTheSourceFailsWithASentence(t *testing.T) {
	cases := map[string]struct {
		store *knowledgestep.Store
		line  knowledgestep.Line
		want  error
	}{
		"no hook":   {&knowledgestep.Store{}, atSource(), knowledgestep.ErrNoStore},
		"no store":  {nil, atSource(), knowledgestep.ErrNoStore},
		"a failure": {&knowledgestep.Store{AtSource: &asker{err: errors.New("down")}}, atSource(), knowledgestep.ErrStore},
		"no question": {
			&knowledgestep.Store{AtSource: &asker{}}, knowledgestep.Line{Step: atSource().Step}, knowledgestep.ErrQuestion,
		},
	}
	for name, c := range cases {
		if _, err := knowledgestep.Run(context.Background(), c.store, c.line); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}
