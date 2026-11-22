// Package rank orders the passages a knowledge search finds: by how well each fits the question, and by fusing a
// words list with a meaning list.
package rank

import (
	"slices"
	"strings"
	"unicode"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// MinFit is how much of the question a passage must cover to be returned. Below it nothing comes back, since nothing
// is better than something weak (6.6 point 6).
const MinFit = 0.5

// NearRepeat is how alike two passages' words are when they count once (6.6 point 5).
const NearRepeat = 0.8

// stopWords are left out of a question, as they fit every passage.
func stopWords() map[string]bool {
	return map[string]bool{
		"a": true, "an": true, "and": true, "are": true, "can": true, "do": true, "does": true, "for": true, "how": true,
		"i": true, "if": true, "in": true, "is": true, "it": true, "me": true, "my": true, "of": true, "on": true,
		"or": true, "the": true, "to": true, "what": true, "when": true, "with": true, "you": true, "your": true,
	}
}

// Rank scores each passage by how much of the question it covers, its address and text read as words, and gives the
// passages that fit well enough, best first (6.6 point 3). Ties go to the passage that names the words more often. A
// waiting passage is taken out before any ranking, by the hooks' one readability predicate.
func Rank(question string, passages []wire.Passage) []wire.Passage {
	passages = Readable(passages)
	asked := distinct(words(question))
	if len(asked) == 0 {
		return nil
	}
	type scored struct {
		passage wire.Passage
		hits    int
	}
	var kept []scored
	for _, passage := range passages {
		seen := words(passage.Address + " " + passage.Text)
		covered, hits := 0, 0
		for _, word := range asked {
			if n := countOf(seen, word); n > 0 {
				covered++
				hits += n
			}
		}
		fit := float64(covered) / float64(len(asked))
		if fit >= MinFit {
			passage.Score = &fit
			kept = append(kept, scored{passage: passage, hits: hits})
		}
	}
	slices.SortStableFunc(kept, func(a, b scored) int {
		if *a.passage.Score != *b.passage.Score {
			return compareDesc(*a.passage.Score, *b.passage.Score)
		}
		return b.hits - a.hits
	})
	ranked := make([]wire.Passage, 0, len(kept))
	for _, entry := range kept {
		ranked = append(ranked, entry.passage)
	}
	return ranked
}

// Readable gives the passages an agent may read: the waiting ones of the learning hooks taken out.
func Readable(passages []wire.Passage) []wire.Passage {
	readable := make([]wire.Passage, 0, len(passages))
	for _, passage := range passages {
		if hooks.ReadablePassage(passage) {
			readable = append(readable, passage)
		}
	}
	return readable
}

func compareDesc(a, b float64) int {
	if a > b {
		return -1
	}
	return 1
}

// Alike tells whether two passages say nearly the same: most of their words are shared.
func Alike(a, b wire.Passage) bool {
	left, right := distinct(words(a.Text)), distinct(words(b.Text))
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	shared := 0
	for _, word := range left {
		if slices.Contains(right, word) {
			shared++
		}
	}
	return float64(shared)/float64(len(left)+len(right)-shared) >= NearRepeat
}

func words(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	stop := stopWords()
	kept := fields[:0]
	for _, word := range fields {
		if !stop[word] {
			kept = append(kept, word)
		}
	}
	return kept
}

func distinct(list []string) []string {
	sorted := slices.Clone(list)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}

func countOf(list []string, word string) int {
	n := 0
	for _, each := range list {
		if each == word {
			n++
		}
	}
	return n
}
