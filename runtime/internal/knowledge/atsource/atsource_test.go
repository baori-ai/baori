package atsource

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	toolSearch = "search"
	toolRead   = "read-doc"
	keyResults = "results"
	keyFileID  = "fileId"
	connDrive  = "drive"
)

// source is a far side of documents with its own search: it answers the search tool with the documents whose text
// holds the question, and the read tool with one document, and counts every call by tool.
type source struct {
	docs    map[string]string
	order   []string
	calls   map[string]int
	failOn  string
	matches []any
}

func newSource(docs ...string) *source {
	s := &source{docs: map[string]string{}, calls: map[string]int{}}
	for i, text := range docs {
		id := fmt.Sprintf("doc-%d", i+1)
		s.docs[id] = text
		s.order = append(s.order, id)
	}
	return s
}

func (s *source) Call(_ context.Context, grant string, input map[string]any) (any, error) {
	tool := grant[strings.Index(grant, "/")+1:]
	s.calls[tool]++
	if tool == s.failOn {
		return nil, errors.New("the far side is down")
	}
	switch tool {
	case toolSearch:
		if s.matches != nil {
			return map[string]any{keyResults: s.matches}, nil
		}
		var found []any
		for _, id := range s.order {
			if strings.Contains(s.docs[id], input["q"].(string)) {
				found = append(found, map[string]any{keyFileID: id})
			}
		}
		return map[string]any{keyResults: found}, nil
	case toolRead:
		return map[string]any{"content": s.docs[input["id"].(string)]}, nil
	}
	return nil, fmt.Errorf("tool %s is not a tool of the fake", tool)
}

func ability(search bool) *connections.Source {
	a := &connections.Source{
		Changes: connections.SourceChanges{
			Tool: "list-changes", Marker: "cursor", Next: "next", Items: "changes", ID: keyFileID, Deleted: "removed",
		},
		Read: connections.SourceRead{Tool: toolRead, ID: "id"},
	}
	if search {
		a.Search = &connections.SourceSearch{
			Tool: toolSearch, Query: "q", Items: keyResults, ID: keyFileID, Location: connDrive,
		}
	}
	return a
}

func setOf(sources ...plan.KnowledgeSource) *plan.Step {
	return &plan.Step{Set: "policies", DataClass: "internal", Sources: sources, Search: "source"}
}

func driveSource() plan.KnowledgeSource {
	return plan.KnowledgeSource{Kind: plan.SourceConnection, Location: "shared", Connection: connDrive}
}

func searcher(far *source, search bool) Searcher {
	table := &connections.Table{Connections: map[string]connections.Connection{connDrive: {Source: ability(search)}}}
	return Searcher{Table: table, Caller: far}
}

func TestAC34AQuestionReadsOnlyTheMatchedDocumentsNeverTheWholeSource(t *testing.T) {
	far := newSource("# Refunds\n\nA refund takes 14 days.", "# Holidays\n\nThe office shuts in August.",
		"# Returns\n\nA refund needs the receipt.", "# Parking\n\nPark at the back.")
	asked, err := searcher(far, true).Search(context.Background(), setOf(driveSource()), "refund")
	if err != nil {
		t.Fatal(err)
	}
	if asked.Read != 2 || far.calls[toolRead] != 2 || far.calls[toolSearch] != 1 {
		t.Fatalf("read %d documents with %v calls, want only the 2 matched", asked.Read, far.calls)
	}
	if far.calls["list-changes"] != 0 {
		t.Fatal("a question listed the whole source")
	}
	onlyMatched(t, asked.Passages)
}

// onlyMatched checks the passages are untrusted and come only from the documents the search matched.
func onlyMatched(t *testing.T, passages []wire.Passage) {
	t.Helper()
	if len(passages) == 0 || !passages[0].Untrusted {
		t.Fatalf("the passages are %+v, want untrusted passages", passages)
	}
	for _, passage := range passages {
		if strings.Contains(passage.Text, "August") || strings.Contains(passage.Text, "Park") {
			t.Fatalf("a document the search did not match was read: %q", passage.Text)
		}
	}
}

func TestAC34TheMatchedDocumentsAreFilledIntoTheBudget(t *testing.T) {
	long := strings.Repeat("refund policy words ", 60)
	far := newSource("# One\n\n"+long, "# Two\n\n"+long+"x", "# Three\n\n"+long+"y")
	set := setOf(driveSource())
	set.MaxKb = 1
	asked, err := searcher(far, true).Search(context.Background(), set, "refund")
	if err != nil {
		t.Fatal(err)
	}
	if asked.Read != 3 || len(asked.Passages) != 0 && len(asked.Passages) >= 3 {
		t.Fatalf("read %d, kept %d passages, want 3 read and fewer kept within 1 KB", asked.Read, len(asked.Passages))
	}
}

func TestAC34EachMatchIsReadOnceAndAtMostMaxMatched(t *testing.T) {
	far := newSource("a", "b")
	for i := 0; i < MaxMatched+5; i++ {
		far.matches = append(far.matches, map[string]any{keyFileID: "doc-1"}, map[string]any{keyFileID: fmt.Sprint("x", i)})
	}
	far.matches = append([]any{"not a document", map[string]any{keyFileID: ""}}, far.matches...)
	if _, err := searcher(far, true).Search(context.Background(), setOf(driveSource()), "a"); err != nil {
		t.Fatal(err)
	}
	if far.calls[toolRead] != MaxMatched {
		t.Fatalf("read %d documents, want each once and at most %d", far.calls[toolRead], MaxMatched)
	}
}

func TestAC34ASourceThatCannotBeAskedAtTheSourceIsNamed(t *testing.T) {
	folder := plan.KnowledgeSource{Kind: plan.SourceFolder, Location: "docs"}
	for name, run := range map[string]func() error{
		"a folder": func() error {
			_, err := searcher(newSource(), true).Search(context.Background(), setOf(folder), "a")
			return err
		},
		"no search": func() error {
			_, err := searcher(newSource(), false).Search(context.Background(), setOf(driveSource()), "a")
			return err
		},
	} {
		if err := run(); !errors.Is(err, ErrNoSearch) {
			t.Errorf("%s: %v, want ErrNoSearch", name, err)
		}
	}
}

func TestAC34AFailedSearchOrReadFailsTheQuestion(t *testing.T) {
	for _, tool := range []string{toolSearch, toolRead} {
		far := newSource("refund")
		far.failOn = tool
		if _, err := searcher(far, true).Search(context.Background(), setOf(driveSource()), "refund"); err == nil {
			t.Errorf("a failed %s gave no error", tool)
		}
	}
}

func TestAC34ATemplatePutsTheQuestionInTheSearchLanguageEscaped(t *testing.T) {
	const want = `fullText contains 'quinn\'s paper\\essay'`
	if got := queryOf("fullText contains '{query}'", `quinn's paper\essay`); got != want {
		t.Fatalf("the query is %s", got)
	}
	if got := queryOf("", "refunds"); got != "refunds" {
		t.Fatalf("with no template the query is %s", got)
	}
}
