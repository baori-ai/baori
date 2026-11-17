package syncs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

var errReReads = errors.New("the re-read store did not answer")

// failing is the embedded store's knowledge with one re-read call failing.
type failing struct {
	meaningful
	call string
}

func (f failing) fail(call string) error {
	if f.call == call {
		return errReReads
	}
	return nil
}

func (f failing) HeldModel(ctx context.Context, tenant, set string) (string, error) {
	if err := f.fail("held"); err != nil {
		return "", err
	}
	return f.meaningful.HeldModel(ctx, tenant, set)
}

func (f failing) ForgetReRead(ctx context.Context, tenant, set string) error {
	if err := f.fail("forget"); err != nil {
		return err
	}
	return f.meaningful.ForgetReRead(ctx, tenant, set)
}

func (f failing) PlanReRead(ctx context.Context, tenant string, reRead store.ReRead) error {
	if err := f.fail("plan"); err != nil {
		return err
	}
	return f.meaningful.PlanReRead(ctx, tenant, reRead)
}

func (f failing) CompleteReRead(ctx context.Context, tenant, set string) error {
	if err := f.fail("complete"); err != nil {
		return err
	}
	return f.meaningful.CompleteReRead(ctx, tenant, set)
}

func TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC46AReReadStoreThatDoesNotAnswerFailsTheSyncAndKeepsTheOldSet(t *testing.T) {
	for _, c := range []struct{ call, model string }{
		{"held", smallModel}, {"forget", smallModel}, {"plan", largeModel}, {"complete", largeModel},
	} {
		r := rigOf(t, 2)
		if _, _, err := r.sync(true); err != nil {
			t.Fatal(err)
		}
		r.set.Embedding = c.model
		s := r.service()
		s.Driver = failing{meaningful: meaningful{r.knowledge()}, call: c.call}
		planned, err := s.Plan(context.Background(), policiesName)
		if err == nil {
			_, err = s.Apply(context.Background(), policiesName, planned.Token, true)
		}
		if !errors.Is(err, errReReads) || r.held() != smallModel || r.documents(policiesName) != 2 {
			t.Errorf("%s failing gave %v and holds %q", c.call, err, r.held())
		}
	}
}
