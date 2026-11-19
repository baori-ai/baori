// Package atsource asks a knowledge set at the source (section 7, B12): a question calls each connection source's own
// search and reads only the documents it matched, cut, ranked and filled into the search budget as the index does.
// Reading everything stays the sync's work.
package atsource

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/rank"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// MaxMatched is how many matching documents of one source a question reads at most, best first as the source gave
// them.
const MaxMatched = 10

// ErrNoSearch marks a source that cannot be asked at the source: a folder, or a package that declares no search.
var ErrNoSearch = errors.New("the source has no search of its own")

// Searcher asks the connection sources of a set through their packages' search tools, called by the guard alone.
type Searcher struct {
	Table  *connections.Table
	Caller knowledge.SourceCaller
}

// Asked is what one question read: the passages filled into the budget and how many documents were read.
type Asked struct {
	Passages []wire.Passage
	Read     int
}

// Search asks every source of the set with the question, reads the documents each matched, and gives the passages
// ranked best first and filled into the set's budget, every one untrusted.
func (s Searcher) Search(ctx context.Context, set *plan.Step, question string) (Asked, error) {
	var found []wire.Passage
	read := 0
	for _, source := range set.Sources {
		connection, ability, err := s.abilityOf(set, source)
		if err != nil {
			return Asked{}, err
		}
		ids, err := s.matched(ctx, source, *ability.Search, question)
		if err != nil {
			return Asked{}, err
		}
		reader := knowledge.Connection{Source: source, Ability: *ability, Caller: s.Caller}
		listing, err := reader.Matched(ctx, set, ids)
		if err != nil {
			return Asked{}, fmt.Errorf("asking %s at the source: %w", connection, err)
		}
		for _, doc := range listing.Docs {
			read++
			found = append(found, doc.Passages...)
		}
	}
	passages := knowledge.Fill(rank.Rank(question, found), set.MaxKb)
	for i := range passages {
		passages[i].Untrusted = true
	}
	return Asked{Passages: passages, Read: read}, nil
}

func (s Searcher) abilityOf(set *plan.Step, source plan.KnowledgeSource) (string, *connections.Source, error) {
	if source.Kind != plan.SourceConnection || s.Table == nil {
		return "", nil, fmt.Errorf("%w: %s asks its sources at the source, but %s is a folder; ask the knowledge "+
			"index instead", ErrNoSearch, set.Set, source.Location)
	}
	ability := s.Table.Connections[source.Connection].Source
	if ability == nil || ability.Search == nil {
		return "", nil, fmt.Errorf("%w: %s asks its sources at the source, but the package of connection %s "+
			"declares no search; ask the knowledge index instead", ErrNoSearch, set.Set, source.Connection)
	}
	return source.Connection, ability, nil
}

// matched calls the source's search tool and gives the ids it matched, each once, at most MaxMatched.
func (s Searcher) matched(
	ctx context.Context, source plan.KnowledgeSource, search connections.SourceSearch, question string,
) ([]string, error) {
	input := map[string]any{search.Query: queryOf(search.Template, question)}
	if search.Location != "" {
		input[search.Location] = source.Location
	}
	answer, err := s.Caller.Call(ctx, source.Connection+"/"+search.Tool, input)
	if err != nil {
		return nil, fmt.Errorf("connection %s could not search: %w", source.Connection, err)
	}
	fields, _ := answer.(map[string]any)
	items, _ := fields[search.Items].([]any)
	var ids []string
	for _, item := range items {
		each, _ := item.(map[string]any)
		id, _ := each[search.ID].(string)
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
		if len(ids) == MaxMatched {
			break
		}
	}
	return ids, nil
}

// queryOf puts the question in the search's template, a backslash and a single quote escaped with a backslash, or
// gives it as it is when the search names no template.
func queryOf(template, question string) string {
	if template == "" {
		return question
	}
	escaped := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(question)
	return strings.ReplaceAll(template, "{query}", escaped)
}
