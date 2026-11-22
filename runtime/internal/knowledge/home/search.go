package home

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// Searcher answers the search of a set homed on a connection from the home's documents.
type Searcher struct {
	Home       *Home
	Connection string
	Now        func() time.Time
}

// Search reads every document of the set, keeps the approved ones and matches the words. A home that cannot be read
// fails the whole search with hooks.ErrHomeUnreachable and no passage; a waiting passage is out of every answer, so a
// retry never shows one.
func (s Searcher) Search(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	docs, err := s.all(ctx, search.Set)
	if err != nil {
		return nil, err
	}
	var found []wire.Passage
	for _, doc := range docs {
		passage := s.passage(doc)
		if !hooks.ReadablePassage(passage) || !matches(passage.Text, search.Words) {
			continue
		}
		found = append(found, passage)
		if search.Limit > 0 && len(found) == search.Limit {
			break
		}
	}
	return found, nil
}

func (s Searcher) all(ctx context.Context, set string) ([]hooks.HomeDocument, error) {
	var docs []hooks.HomeDocument
	cursor := ""
	for range maxPages {
		page, next, err := s.Home.List(ctx, set, cursor)
		if err != nil {
			return nil, err
		}
		docs = append(docs, page...)
		if next == "" {
			return docs, nil
		}
		cursor = next
	}
	return nil, fmt.Errorf("%w: the home of %s lists more pages than a search reads", hooks.ErrHomeUnreachable, set)
}

func (s Searcher) passage(doc hooks.HomeDocument) wire.Passage {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	p := doc.Provenance
	return wire.Passage{
		Text: doc.Body, Address: "home/" + doc.Set + "/" + doc.Name, Document: doc.Name,
		Source:    wire.PassageSource{Name: s.Connection + "/" + doc.Set},
		DataClass: "internal", Date: now(), Version: doc.ETag, Untrusted: true,
		Learning: &wire.Learning{
			State: stateOf(p), Origin: string(p.Origin), Lesson: p.Lesson, Evidence: p.Evidence, ApprovedBy: p.ApprovedBy,
		},
	}
}

// stateOf is the document's state; an unsaid one is the narrower one, waiting for a learned document, which a person
// must approve, and approved for a person's or a run's, as the hooks layer stamps them.
func stateOf(p hooks.Provenance) string {
	switch {
	case p.State != "":
		return p.State
	case p.Origin == hooks.OriginLearned:
		return hooks.StateWaiting
	default:
		return hooks.StateApproved
	}
}

func matches(text, words string) bool {
	lower := strings.ToLower(text)
	for _, word := range strings.Fields(strings.ToLower(words)) {
		if !strings.Contains(lower, word) {
			return false
		}
	}
	return true
}
