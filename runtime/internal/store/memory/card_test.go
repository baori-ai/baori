package memory

import (
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestACardIsKeptPerConnectionAndRevision(t *testing.T) {
	m := New()
	first := store.Card{
		ApprovalID: firstApproval, Connection: slackChannel, Ref: "C1:1", Revision: 1,
		State: store.CardOpen,
	}
	steps := []store.Card{
		first,
		{
			ApprovalID: firstApproval, Connection: slackChannel, Ref: "C1:1", Revision: 1, State: store.CardVoided,
			ReplacedBy: "C1:2",
		},
		{
			ApprovalID: firstApproval, Connection: slackChannel, Ref: "C1:2", Revision: 2, State: store.CardOpen,
			Nudged: []string{"remind"},
		},
	}
	for _, card := range steps {
		if err := m.SaveCard(card); err != nil {
			t.Fatal(err)
		}
	}
	got, err := m.Cards(firstApproval)
	if err != nil {
		t.Fatal(err)
	}
	want := []store.Card{steps[1], steps[2]}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	got[1].Nudged[0] = "changed"
	again, _ := m.Cards(firstApproval)
	if again[1].Nudged[0] != "remind" {
		t.Errorf("got %q, want the saved copy untouched", again[1].Nudged[0])
	}
	if none, _ := m.Cards("apr_2"); len(none) != 0 {
		t.Errorf("got %v, want no cards", none)
	}
}

const (
	firstApproval = "apr_1"
	slackChannel  = "slack"
)
