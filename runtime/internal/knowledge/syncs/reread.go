package syncs

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ReReads is a knowledge store that keeps, beside its knowledge tables, the model each set's vectors were made with
// and one planned re-read per set, so a guard restart resumes a re-read rather than forgetting it.
type ReReads interface {
	HeldModel(ctx context.Context, tenant, set string) (string, error)
	ReReadOf(ctx context.Context, tenant, set string) (store.ReRead, bool, error)
	PlanReRead(ctx context.Context, tenant string, reRead store.ReRead) error
	ForgetReRead(ctx context.Context, tenant, set string) error
	CompleteReRead(ctx context.Context, tenant, set string) error
}

// reReadOf plans the re-read a sync of a set makes when the model its stored vectors were made with is not the one it
// is pinned to. The same plan again is kept, so the sync resumes it; a set whose vectors fit its pinned model again
// forgets a plan it no longer needs. A store that keeps no models, or a set with no pinned model, plans none.
func (s *Service) reReadOf(ctx context.Context, set *plan.Step, pricing *knowledge.Pricing) (*store.ReRead, error) {
	keeper, keeps := s.Driver.(ReReads)
	if !keeps || pricing == nil {
		return nil, nil
	}
	held, err := keeper.HeldModel(ctx, knowledge.Tenant, set.Set)
	if err != nil {
		return nil, fmt.Errorf("the knowledge store could not say the model of %s: %w", set.Set, err)
	}
	if held == "" || held == pricing.Model {
		if err := keeper.ForgetReRead(ctx, knowledge.Tenant, set.Set); err != nil {
			return nil, fmt.Errorf("the knowledge store could not forget the re-read of %s: %w", set.Set, err)
		}
		return nil, nil
	}
	reRead := store.ReRead{
		Set: set.Set, From: held, To: pricing.Model, Copy: store.ReReadCopy(set.Set, pricing.Model),
	}
	if err := keeper.PlanReRead(ctx, knowledge.Tenant, reRead); err != nil {
		return nil, fmt.Errorf("the knowledge store could not plan the re-read of %s: %w", set.Set, err)
	}
	return &reRead, nil
}

// readStep is the set step a sync reads: the set itself, or with a planned re-read its copy under the new model.
func readStep(set *plan.Step, reRead *store.ReRead) *plan.Step {
	if reRead == nil {
		return set
	}
	step := *set
	step.Set, step.Embedding = reRead.Copy, reRead.To
	return &step
}

// switchTo completes a planned re-read once its apply read every document in with its vectors: the set switches to
// the copy in one transaction. A re-read with a failed source or passages waiting stays planned for the next sync.
func (s *Service) switchTo(ctx context.Context, found held, applied knowledge.Applied) (bool, error) {
	if found.reRead == nil || applied.Outcome != knowledge.OutcomeSynced || applied.Waiting > 0 {
		return false, nil
	}
	keeper, _ := s.Driver.(ReReads)
	if err := keeper.CompleteReRead(ctx, knowledge.Tenant, found.set); err != nil {
		return false, fmt.Errorf("the knowledge store could not switch %s to %s: %w", found.set, found.reRead.To, err)
	}
	return true, nil
}
