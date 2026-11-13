package memory

import (
	"context"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// PersonalKeepDays is how long a memory with personal fields keeps a record after its last write when the class names
// no keepDays: one year.
const PersonalKeepDays = 365

// SweepLimit is the most expired records one sweep removes, so a long backlog is removed over several sweeps.
const SweepLimit = 500

// SweepEvery is the least time between two scans of a memory store for expired records. The fake store is scanned
// on each tick of the guard's one-second expiry clock.
const SweepEvery = time.Second

// DurableSweepEvery is the least time between two scans of a durable memory store, the embedded file or Postgres,
// where a scan is a query through the (tenant, expires) index rather than a walk of a map in the guard.
const DurableSweepEvery = time.Minute

// SweepInterval is the least time between two scans of a store: a minute for a durable store, a second otherwise.
func SweepInterval(durable bool) time.Duration {
	if durable {
		return DurableSweepEvery
	}
	return SweepEvery
}

// KeptFor is how many days a record is kept after its last write: the class's keepDays, a year when a field is
// personal, and 0 for a memory kept until it is forgotten.
func KeptFor(shape Shape, keepDays int) int {
	if keepDays > 0 {
		return keepDays
	}
	if len(shape.Personal) > 0 {
		return PersonalKeepDays
	}
	return 0
}

// Expires is when a record written now expires. Only a write calls it, so the clock restarts on a write and a recall
// never extends it.
func Expires(shape Shape, keepDays int, written time.Time) *time.Time {
	days := KeptFor(shape, keepDays)
	if days == 0 {
		return nil
	}
	at := written.UTC().AddDate(0, 0, days)
	return &at
}

// Expired says whether a record is past its date at now; a record exactly at its date is not yet.
func Expired(record wire.Record, now time.Time) bool {
	return record.Expires != nil && record.Expires.Before(now)
}

// Sweep removes the records of a tenant that are past their date at now, read from the engine's clock, and says how
// many it removed.
func Sweep(ctx context.Context, driver wire.Driver, tenant string, now time.Time) (int, error) {
	keys, err := driver.ScanExpired(ctx, wire.Scan{Tenant: tenant, Now: now.UTC(), Limit: SweepLimit})
	if err != nil {
		return 0, fmt.Errorf("the memory store could not list expired records: %w", err)
	}
	removed := 0
	for _, key := range keys {
		count, err := driver.Delete(ctx, key)
		if err != nil {
			return removed, fmt.Errorf("the memory store could not remove an expired record of %s: %w", key.Memory, err)
		}
		removed += count
	}
	return removed, nil
}
