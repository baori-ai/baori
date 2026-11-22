package rewrite_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
)

type listed struct {
	kwire.Driver
	refs []kwire.DocumentRef
	err  error
}

func (l listed) ListDocuments(context.Context, kwire.Scope) ([]kwire.DocumentRef, error) {
	return l.refs, l.err
}

type paged struct {
	hooks.Layer
	pages map[string][]hooks.Version
	next  map[string]string
	err   error
}

func (p paged) Learned(_ context.Context, _, _, cursor string, _ int) ([]hooks.Version, string, error) {
	return p.pages[cursor], p.next[cursor], p.err
}

func versionOf(id string, body string) hooks.Version {
	return hooks.Version{Ref: refOf(id), Body: json.RawMessage(body)}
}

// TestTheSetReaderTellsLearnedFromConnected pages the learned entries and lists the rest as connected.
func TestTheSetReaderTellsLearnedFromConnected(t *testing.T) {
	doc, _ := json.Marshal(docOf(rewrite.Doc{ID: refundsDoc, Text: oldText}))
	layer := paged{
		pages: map[string][]hooks.Version{"": {versionOf(refundsDoc, string(doc))}, "c1": {versionOf("raw", `"x"`)}},
		next:  map[string]string{"": "c1", "c1": "c1"},
	}
	r := rewrite.SetReader{Layer: layer, Documents: listed{refs: []kwire.DocumentRef{
		{Document: refundsDoc}, {Document: termsDoc}, {Document: termsDoc},
	}}}
	got, err := r.Entries(context.Background(), tenant, set)
	if err != nil {
		t.Fatal(err)
	}
	want := []rewrite.Entry{
		{ID: refundsDoc, Text: oldText, Learned: true},
		{ID: "raw", Text: `"x"`, Learned: true},
		{ID: termsDoc},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d is %+v, want %+v", i, got[i], want[i])
		}
	}
	if _, err := (rewrite.SetReader{Layer: paged{err: errDown}, Documents: listed{}}).Entries(
		context.Background(), tenant, set); err == nil {
		t.Error("a layer that failed gave entries")
	}
	if _, err := (rewrite.SetReader{Layer: layer, Documents: listed{err: errDown}}).Entries(
		context.Background(), tenant, set); err == nil {
		t.Error("a driver that failed gave entries")
	}
}

// TestAFailureNamesItsCheck holds the sentence of a failed check.
func TestAFailureNamesItsCheck(t *testing.T) {
	failed := rewrite.Check(rewrite.Proposal{Set: set}, nil, signed())
	if failed == nil || !strings.Contains(failed.Error(), "failed the lesson-findable check: lesson L-1") {
		t.Errorf("got %v", failed)
	}
}
