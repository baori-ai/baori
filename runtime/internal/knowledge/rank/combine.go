package rank

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// fusion is the constant of reciprocal rank fusion: a passage's share of a list falls as 1 / (fusion + its place), so
// the first places of either list count most and neither list's own scores need to be comparable.
const fusion = 60

// MinNear is the least cosine similarity a passage found by meaning needs to be kept.
const MinNear = 0.3

// Combine joins the words list and the meaning list, each best first, by rank: a passage in both counts in both, and
// one found by meaning alone is kept when it is near enough the question (6.6 point 3). Waiting passages are taken
// out of both lists first.
func Combine(byWords, byMeaning []wire.Passage) []wire.Passage {
	byWords, byMeaning = Readable(byWords), Readable(byMeaning)
	type joined struct {
		passage wire.Passage
		score   float64
		first   int
	}
	var order []string
	found := map[string]*joined{}
	add := func(list []wire.Passage) {
		for place, passage := range list {
			key := passage.Document + "\x00" + passage.Address
			share := 1.0 / float64(fusion+place+1)
			if one, seen := found[key]; seen {
				one.score += share
				continue
			}
			found[key] = &joined{passage: passage, score: share, first: len(order)}
			order = append(order, key)
		}
	}
	add(byWords)
	add(near(byMeaning))
	all := make([]*joined, 0, len(order))
	for _, key := range order {
		all = append(all, found[key])
	}
	slices.SortStableFunc(all, func(a, b *joined) int {
		if a.score != b.score {
			return compareDesc(a.score, b.score)
		}
		return a.first - b.first
	})
	combined := make([]wire.Passage, 0, len(all))
	for _, one := range all {
		score := one.score
		one.passage.Score = &score
		combined = append(combined, one.passage)
	}
	return combined
}

func near(passages []wire.Passage) []wire.Passage {
	kept := make([]wire.Passage, 0, len(passages))
	for _, passage := range passages {
		if passage.Score == nil || *passage.Score >= MinNear {
			kept = append(kept, passage)
		}
	}
	return kept
}
