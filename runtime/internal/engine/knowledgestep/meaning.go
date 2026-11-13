package knowledgestep

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Meaning is how a live search turns its question into a vector: the pinned embedding models and the guard's
// embedders by connection. Fakes mode has none, so it never calls a model for a search (6.11 guard check 8).
type Meaning struct {
	Models    map[string]models.Embedding
	Embedders map[string]models.Embedder
}

// Meter holds an embedding call's worst case in the run's budget before it is made and settles what it cost after.
type Meter interface {
	Reserve(id string, worst *events.Cost) *ledger.Refusal
	Settle(id string, cost *events.Cost, estimate bool)
}

// questionTokens bounds the tokens of a question: no token is shorter than one byte, and a few go to the request.
func questionTokens(question string) int {
	return len(question) + 8
}

// personal says whether a set's data class keeps it from being embedded unless the class declares the override.
func personal(set *plan.Step) bool {
	return (set.DataClass == "personal" || set.DataClass == "secret") && !set.PersonalEmbedding
}

// vectorOf gives the question's vector and what it cost, or no vector when the search stays by words: no pinned
// model, a store that does not search by meaning, a personal set, no budget left, or a call that did not answer. A
// vector of another size than the pinned model's is refused (6.11 guard check 9).
func (s *Store) vectorOf(ctx context.Context, set *plan.Step, question string, meter Meter) ([]float64, *events.Cost) {
	model, embedder := s.embedderOf(set, meter)
	if embedder == nil {
		return nil, nil
	}
	id := "embed:" + set.Set
	if refusal := meter.Reserve(id, model.Cost(questionTokens(question))); refusal != nil {
		return nil, nil
	}
	answer := embedder.Embed(ctx, models.EmbedRequest{Model: model.Model, Texts: []string{question}})
	if answer.Outcome != models.OutcomeAnswered {
		meter.Settle(id, nil, false)
		return nil, nil
	}
	cost := model.Cost(answer.TokensIn)
	meter.Settle(id, cost, answer.Estimate)
	if len(answer.Vectors) != 1 || len(answer.Vectors[0]) != model.Dimensions {
		return nil, cost
	}
	return answer.Vectors[0], cost
}

// embedderOf is the pinned embedding model of a set and what calls it, or nil when the set searches by words only.
func (s *Store) embedderOf(set *plan.Step, meter Meter) (models.Embedding, models.Embedder) {
	if s.Meaning == nil || meter == nil || set.Embedding == "" || personal(set) ||
		!s.Driver.Declare().Abilities.Meaning {
		return models.Embedding{}, nil
	}
	model, known := s.Meaning.Models[set.Embedding]
	if !known {
		return model, nil
	}
	return model, s.Meaning.Embedders[model.Connection]
}
