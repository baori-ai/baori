package research_test

import (
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/research"
)

func TestTheSplitsQuestionsAreReadFromItsFieldOrItsList(t *testing.T) {
	listed := []any{"one", 2, "three"}
	for _, value := range []any{listed, map[string]any{"questions": listed}} {
		if got := research.QuestionsOf(value); !reflect.DeepEqual(got, []string{"one", "three"}) {
			t.Errorf("%v gave %v", value, got)
		}
	}
	if got := research.QuestionsOf("none"); len(got) != 0 {
		t.Errorf("a string gave %v", got)
	}
}

func TestTheJoinsOutputAsksAgainOrAnswers(t *testing.T) {
	whole := map[string]any{"summary": "s"}
	cases := []struct {
		value any
		want  research.Joined
	}{
		{"plain", research.Joined{Answer: "plain"}},
		{map[string]any{"again": true, "answer": "a"}, research.Joined{Again: true, Answer: "a"}},
		{map[string]any{"again": true}, research.Joined{Again: true}},
		{whole, research.Joined{Answer: whole}},
	}
	for _, c := range cases {
		if got := research.JoinedOf(c.value); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v gave %v", c.value, got)
		}
	}
}

func TestAValueIsKeptAsPlainJSON(t *testing.T) {
	got := research.Plain([]research.Gap{{Question: "q", Reason: "r"}})
	want := []any{map[string]any{"question": "q", "reason": "r"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}
