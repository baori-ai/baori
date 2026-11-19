package knowledge

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge/rank"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// DefaultMaxKb is the budget of one search when the set names none: 2 KB, the size of the memory cap (6.5).
const DefaultMaxKb = 2

// Tenant is the one tenant of an installation, stamped by the guard on every call to a knowledge driver.
const Tenant = "default"

// candidates is how many passages a search asks the driver for before the guard ranks and fills.
const candidates = 50

// Query is one search: the set, the question, the budget and the subject a filtered search is limited to.
type Query struct {
	Set           string
	Question      string
	MaxKb         int
	SubjectKind   string
	SubjectDigest string
	Vector        []float64
	Model         string
}

// Fill takes ranked passages best first into the budget, whole (6.6 point 4): a passage that would pass the budget
// ends the fill, so the weakest are dropped first and nothing is cut. A near repeat of one already taken counts once.
func Fill(ranked []wire.Passage, maxKb int) []wire.Passage {
	if maxKb <= 0 {
		maxKb = DefaultMaxKb
	}
	room := maxKb * 1024
	var taken []wire.Passage
	for _, passage := range ranked {
		if repeats(taken, passage) {
			continue
		}
		size := Size(passage)
		if size > room {
			break
		}
		room -= size
		taken = append(taken, passage)
	}
	return taken
}

// Size is how many bytes a passage takes of the budget: the passage as the agent receives it.
func Size(passage wire.Passage) int {
	data, _ := json.Marshal(passage)
	return len(data)
}

func repeats(taken []wire.Passage, passage wire.Passage) bool {
	for _, each := range taken {
		if rank.Alike(each, passage) {
			return true
		}
	}
	return false
}

// Search runs one search through a driver by words, and by meaning too when the query holds the question's vector,
// the tenant stamped: it ranks what the driver found, combines the two lists by rank, fills the budget and marks every
// passage untrusted (6.8). A driver that fails fails the search; it is never an empty result.
func Search(ctx context.Context, driver wire.Driver, query Query) ([]wire.Passage, error) {
	found, err := driver.SearchWords(ctx, wire.Search{
		Tenant: Tenant, Set: query.Set, Words: query.Question, Limit: candidates,
		SubjectKind: query.SubjectKind, SubjectDigest: query.SubjectDigest,
	})
	if err != nil {
		return nil, fmt.Errorf("the knowledge store could not search %s: %w", query.Set, err)
	}
	ranked := rank.Rank(query.Question, found)
	if len(query.Vector) > 0 {
		nearest, err := driver.SearchMeaning(ctx, wire.Search{
			Tenant: Tenant, Set: query.Set, Vector: query.Vector, Model: query.Model, Limit: candidates,
			SubjectKind: query.SubjectKind, SubjectDigest: query.SubjectDigest,
		})
		if err != nil {
			return nil, fmt.Errorf("the knowledge store could not search %s by meaning: %w", query.Set, err)
		}
		ranked = rank.Combine(ranked, nearest)
	}
	passages := Fill(ranked, query.MaxKb)
	for i := range passages {
		passages[i].Untrusted = true
	}
	return passages, nil
}
