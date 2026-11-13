package main

import (
	"context"
	"fmt"
	"os"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
)

// syncsOf is the knowledge sync service over the store searches run on: the sets the loaded plans search, their
// folders read from the project the guard runs in, and their pinned embedding model called only by the guard.
func syncsOf(s serving, plans *server.Plans, p engineParts) *syncs.Service {
	if p.knowledge == nil || p.knowledge.Driver == nil {
		return nil
	}
	meaning := p.knowledge.Meaning
	service := &syncs.Service{
		Driver: p.knowledge.Driver, Folders: os.DirFS("."), Audit: s.logger, Spend: p.spend,
		Sets: func(name string) (*plan.Step, bool) { return setIn(plans, name) },
		Pricing: func(set *plan.Step) *knowledge.Pricing {
			model, ok := pinnedOf(meaning, set)
			if !ok {
				return nil
			}
			return &knowledge.Pricing{Model: set.Embedding, Dimensions: model.Dimensions, Cost: model.Cost}
		},
		Embed: func(set *plan.Step) knowledge.Embedder {
			model, ok := pinnedOf(meaning, set)
			if !ok || meaning.Embedders[model.Connection] == nil {
				return nil
			}
			return embedderOf(meaning.Embedders[model.Connection], model)
		},
	}
	if s.clock != nil {
		service.Now = s.clock.Now
	}
	return service
}

func pinnedOf(meaning *knowledgestep.Meaning, set *plan.Step) (models.Embedding, bool) {
	if meaning == nil || set.Embedding == "" {
		return models.Embedding{}, false
	}
	model, ok := meaning.Models[set.Embedding]
	return model, ok
}

// embedderOf embeds one document's passages in one call and refuses vectors of another size than the pinned model's.
func embedderOf(embedder models.Embedder, model models.Embedding) knowledge.Embedder {
	return func(ctx context.Context, texts []string) ([][]float64, *events.Cost, error) {
		answer := embedder.Embed(ctx, models.EmbedRequest{Model: model.Model, Texts: texts})
		cost := model.Cost(answer.TokensIn)
		if answer.Outcome != models.OutcomeAnswered {
			return nil, cost, fmt.Errorf("the embedding model %s did not answer: %s", model.Model, answer.Reason)
		}
		for _, vector := range answer.Vectors {
			if len(vector) != model.Dimensions {
				return nil, cost, fmt.Errorf("the embedding model %s gave a vector of %d, not %d", model.Model,
					len(vector), model.Dimensions)
			}
		}
		return answer.Vectors, cost, nil
	}
}

// setIn finds a knowledge set a loaded plan searches.
func setIn(plans *server.Plans, name string) (*plan.Step, bool) {
	var found *plan.Step
	for _, agent := range plans.Agents() {
		loaded, err := plans.Lookup(agent.Agent)
		if err != nil {
			continue
		}
		plan.Walk(loaded, func(_ string, step *plan.Step) {
			if step.Kind == plan.KindKnowledge && step.Set == name && found == nil {
				found = step
			}
		})
	}
	return found, found != nil
}
