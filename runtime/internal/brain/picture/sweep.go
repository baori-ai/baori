package picture

import (
	"context"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// Retention forgets happenings and their touches once they are older than the run record retention age, the same
// age and the same daily sweep as the run records. The things stay.
type Retention struct {
	Picture brain.Picture
	Age     time.Duration
}

// Sweep forgets the happenings older than the age at now and says how many it forgot.
func (r Retention) Sweep(ctx context.Context, tenant string, now time.Time) (int, error) {
	return r.Picture.Sweep(ctx, tenant, now.Add(-r.Age))
}
