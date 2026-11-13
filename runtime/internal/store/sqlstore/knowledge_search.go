package sqlstore

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// Words is how a dialect searches passages by words through its full-text index. Query takes, in order, the match
// text, the tenant, the set, the subject digest (empty for no filter), the subject kind and digest, and the limit.
// Match turns the asked words, already letters and digits only, into the match text.
type Words struct {
	Query string
	Match func(tokens []string) string
}

// The bounds of one search: the candidates a driver gives when none are asked, the most it ever gives, and the most
// words of a question that reach the index.
const (
	DefaultCandidates = 20
	MaxCandidates     = 100
	maxTokens         = 32
	maxTokenLength    = 64
)

// ErrNoMeaning answers a search by meaning on a store that has no vector column.
var ErrNoMeaning = errors.New("this knowledge store searches by words only")

// Limit is the number of candidates a search gives: the asked limit within one and MaxCandidates, or the default.
func Limit(asked int) int {
	switch {
	case asked <= 0:
		return DefaultCandidates
	case asked > MaxCandidates:
		return MaxCandidates
	default:
		return asked
	}
}

// Tokens are the words of a question the index sees: runs of letters and digits, lowercased, so no quote, operator
// or SQL fragment of the question ever reaches the match text.
func Tokens(question string) []string {
	fields := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	tokens := make([]string, 0, min(len(fields), maxTokens))
	for _, field := range fields {
		if len(tokens) == maxTokens {
			break
		}
		if len(field) <= maxTokenLength {
			tokens = append(tokens, field)
		}
	}
	return tokens
}

// SearchWords gives the passages of a set that hold one of the asked words, best first by the index's rank, each
// scored by the share of the asked words it holds; the guard ranks them again.
func (k *Knowledge) SearchWords(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	tokens := Tokens(search.Words)
	if len(tokens) == 0 {
		return nil, nil
	}
	rows, err := k.s.db.QueryContext(ctx, k.s.q(k.s.d.Words.Query), k.s.d.Words.Match(tokens), search.Tenant,
		search.Set, search.SubjectDigest, search.SubjectKind, search.SubjectDigest, Limit(search.Limit))
	if err != nil {
		return nil, knowledgeErr(err)
	}
	defer func() { _ = rows.Close() }()
	var found []wire.Passage
	for rows.Next() {
		var body string
		var passage wire.Passage
		if err := rows.Scan(&body); err != nil {
			return nil, knowledgeErr(err)
		}
		if err := decode(body, &passage); err != nil {
			return nil, err
		}
		score := share(passage, tokens)
		passage.Score = &score
		found = append(found, passage)
	}
	return found, knowledgeErr(rows.Err())
}

// SearchMeaning is not an ability of a store without a vector column.
func (k *Knowledge) SearchMeaning(context.Context, wire.Search) ([]wire.Passage, error) {
	return nil, ErrNoMeaning
}

// share is the part of the asked words a passage holds, at least a little above nothing for a passage the index
// matched by a word's start.
func share(passage wire.Passage, tokens []string) float64 {
	text := strings.ToLower(passage.Address + " " + passage.Text)
	held := 0
	for _, token := range tokens {
		if strings.Contains(text, token) {
			held++
		}
	}
	return max(float64(held), 0.5) / float64(len(tokens))
}
