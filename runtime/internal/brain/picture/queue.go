package picture

import (
	"context"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// CounterName is the one item of KindBrainQueue each tenant has: the count of happenings waiting to be filed.
const CounterName = "queued"

// CounterLife is how long the counter lives after its last change; every change renews it.
const CounterLife = 30 * 24 * time.Hour

func counterKey(tenant string) frontdesk.Key {
	return frontdesk.Key{Tenant: tenant, Kind: frontdesk.KindBrainQueue, Name: CounterName}
}

// Queued reads the front desk's count of happenings waiting for a tenant, zero when none is, without opening the run
// database.
func Queued(ctx context.Context, desk frontdesk.Desk, tenant string) (int64, error) {
	item, found, err := desk.Get(ctx, counterKey(tenant))
	if err != nil || !found || item.Count < 0 {
		return 0, err
	}
	return item.Count, nil
}

// Count moves the front desk's count of waiting happenings by a number, up when inputs queue and down when intake
// files.
func Count(ctx context.Context, desk frontdesk.Desk, tenant string, by int64, now time.Time) error {
	if by == 0 {
		return nil
	}
	_, err := desk.Increment(ctx, counterKey(tenant), by, now.Add(CounterLife))
	return err
}
