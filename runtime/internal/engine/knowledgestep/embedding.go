package knowledgestep

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrEmbedding marks a set whose pinned embedding model is not the one its stored vectors were made with.
var ErrEmbedding = errors.New("the embedding model of a knowledge set changed")

// checkEmbedding refuses a set pinned to one embedding model while its store holds vectors of another: a changed model
// is a planned re-read, never a silent switch (6.11 guard check 12). A set with no pinned model searches by words.
func checkEmbedding(set *plan.Step, declared wire.Declaration) error {
	if set.Embedding == "" || declared.Embedding == nil || declared.Embedding.Model == set.Embedding {
		return nil
	}
	return fmt.Errorf("%w: %s is pinned to %s and its store holds vectors made with %s; plan a re-read of the "+
		"set with the new model before it is used", ErrEmbedding, set.Set, set.Embedding, declared.Embedding.Model)
}

// modelHolder is a store that keeps, per set, the embedding model its vectors were made with.
type modelHolder interface {
	HeldModel(ctx context.Context, tenant, set string) (string, error)
}

// declared is what the driver says about itself, with the model a set's stored vectors were made with when the store
// keeps it, so a changed model is refused before a question is embedded.
func (s *Store) declared(ctx context.Context, set *plan.Step) (wire.Declaration, error) {
	declared := s.Driver.Declare()
	holder, keeps := s.Driver.(modelHolder)
	if !keeps || set.Embedding == "" {
		return declared, nil
	}
	model, err := holder.HeldModel(ctx, knowledge.Tenant, set.Set)
	if err != nil {
		return declared, fmt.Errorf("%w: %w", ErrStore, err)
	}
	if model != "" {
		declared.Embedding = &wire.Embedding{Model: model}
	}
	return declared, nil
}

// reReadKeeper is a store that keeps a set's planned re-read beside its knowledge tables.
type reReadKeeper interface {
	ReReadOf(ctx context.Context, tenant, set string) (store.ReRead, bool, error)
}

// plannedReRead is the step a search of a set reads while the store keeps a re-read of it planned: the set under the
// model its stored vectors were made with, so the old vectors answer until the switch writes the new ones.
func (s *Store) plannedReRead(ctx context.Context, set *plan.Step) (*plan.Step, bool, error) {
	keeper, keeps := s.Driver.(reReadKeeper)
	if !keeps || set.Embedding == "" {
		return nil, false, nil
	}
	reRead, planned, err := keeper.ReReadOf(ctx, knowledge.Tenant, set.Set)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", ErrStore, err)
	}
	if !planned || reRead.To != set.Embedding {
		return nil, false, nil
	}
	step := *set
	step.Embedding = reRead.From
	return &step, true, nil
}

// modelOf is the model a step searches with, or none for no step.
func modelOf(step *plan.Step) string {
	if step == nil {
		return ""
	}
	return step.Embedding
}
