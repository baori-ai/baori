package claimtable

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// TakeLease takes a lease in one upsert that overwrites only a lease that lapsed by now or is the holder's own.
func (t *Table) TakeLease(ctx context.Context, lease store.Lease, now time.Time) (store.Lease, bool, error) {
	taken := false
	err := t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx, t.d.Q(`INSERT INTO leases (scope, lkey, holder, until_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (scope, lkey) DO UPDATE SET holder = excluded.holder, until_at = excluded.until_at
			WHERE leases.until_at <= ? OR leases.holder = excluded.holder`),
			lease.Scope, lease.Key, lease.Holder, nanos(lease.Until), nanos(now))
		if err != nil {
			return failed("taking a lease", err)
		}
		changed, err := done.RowsAffected()
		taken = changed == 1
		return failed("taking a lease", err)
	})
	if err != nil || taken {
		return lease, taken, err
	}
	held, _, err := t.read(ctx, lease.Scope, lease.Key)
	return held, false, err
}

// FreeLease drops a lease while the holder given holds it.
func (t *Table) FreeLease(ctx context.Context, scope, key, holder string) (bool, error) {
	freed := false
	err := t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx, t.d.Q(`DELETE FROM leases WHERE scope = ? AND lkey = ? AND holder = ?`),
			scope, key, holder)
		if err != nil {
			return failed("freeing a lease", err)
		}
		changed, err := done.RowsAffected()
		freed = changed == 1
		return failed("freeing a lease", err)
	})
	return freed, err
}

// HeldLease reads a lease that has not lapsed by now.
func (t *Table) HeldLease(ctx context.Context, scope, key string, now time.Time) (store.Lease, bool, error) {
	held, found, err := t.read(ctx, scope, key)
	if err != nil || !found || !now.Before(held.Until) {
		return store.Lease{}, false, err
	}
	return held, true, nil
}

func (t *Table) read(ctx context.Context, scope, key string) (store.Lease, bool, error) {
	held := store.Lease{Scope: scope, Key: key}
	var until int64
	err := t.d.DB.QueryRowContext(ctx, t.d.Q(`SELECT holder, until_at FROM leases WHERE scope = ? AND lkey = ?`),
		scope, key).Scan(&held.Holder, &until)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Lease{}, false, nil
	}
	if err != nil {
		return store.Lease{}, false, failed("reading a lease", err)
	}
	held.Until = timeOf(until)
	return held, true, nil
}
