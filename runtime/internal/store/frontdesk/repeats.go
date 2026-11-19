package frontdesk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// WakeScope is the repeat scope a route wake claims under, kept as a wake claim; every other scope is a webhook
// de-duplication or idempotency repeat.
const WakeScope = "wake"

// moved is a store whose repeat keys and rate limits live on the front desk rather than in its own tables, its
// callers unchanged: the run each repeat started lives in the run database, so the desk is never its only copy.
type moved struct {
	store.Store
	desk   Desk
	tenant string
}

// repeatDoc is what the desk keeps of a repeat key.
type repeatDoc struct {
	Digest string `json:"digest"`
	RunID  string `json:"runId,omitempty"`
}

func (m moved) key(scope, name string) Key {
	kind := WebhookDedup
	if scope == WakeScope {
		kind = WakeClaim
	}
	return Key{Tenant: m.tenant, Kind: kind, Name: scope + "\x00" + name}
}

func (m moved) put(record store.Repeat, onlyIfAbsent bool) (Outcome, error) {
	value, _ := json.Marshal(repeatDoc{Digest: record.Digest, RunID: record.RunID})
	return m.desk.Put(context.Background(), Put{
		Item: Item{Key: m.key(record.Scope, record.Key), Value: value, ExpiresAt: record.Expires}, OnlyIfAbsent: onlyIfAbsent,
	})
}

// Repeat reads the live record of a repeat key.
func (m moved) Repeat(scope, key string, _ time.Time) (store.Repeat, bool, error) {
	held, found, err := m.desk.Get(context.Background(), m.key(scope, key))
	if err != nil || !found {
		return store.Repeat{}, false, err
	}
	var doc repeatDoc
	if err := json.Unmarshal(held.Value, &doc); err != nil {
		return store.Repeat{}, false, fmt.Errorf("%w: reading a repeat key: %w", ErrUnreachable, err)
	}
	return store.Repeat{Scope: scope, Key: key, Digest: doc.Digest, RunID: doc.RunID, Expires: held.ExpiresAt}, true, nil
}

// SaveRepeat keeps a repeat record until it expires.
func (m moved) SaveRepeat(record store.Repeat) error {
	_, err := m.put(record, false)
	return err
}

// ClaimRepeat claims a key with a pending record by one only-if-absent put, so of two guards exactly one claims it,
// or gives the record that holds it.
func (m moved) ClaimRepeat(claim store.Repeat, now time.Time) (store.Repeat, bool, error) {
	claim.RunID = ""
	outcome, err := m.put(claim, true)
	if err != nil || outcome == Written {
		return claim, err == nil, err
	}
	held, found, err := m.Repeat(claim.Scope, claim.Key, now)
	if err == nil && !found {
		err = fmt.Errorf("%w: the repeat key was claimed and let go at once", ErrUnreachable)
	}
	return held, false, err
}

// pending reads the pending claim whose lease is given, as a compare-and-set expects it; false when the key holds a
// run or another claim.
func (m moved) pending(scope, key string, lease time.Time) (Match, bool, error) {
	held, found, err := m.desk.Get(context.Background(), m.key(scope, key))
	if err != nil || !found || !held.ExpiresAt.Equal(lease) {
		return Match{}, false, err
	}
	var doc repeatDoc
	if err := json.Unmarshal(held.Value, &doc); err != nil {
		return Match{}, false, fmt.Errorf("%w: reading a repeat claim: %w", ErrUnreachable, err)
	}
	if doc.RunID != "" {
		return Match{}, false, nil
	}
	return Match{Value: held.Value, ExpiresAt: held.ExpiresAt}, true, nil
}

// SettleRepeat keeps the run of a claim only while the key still holds that pending claim, by its lease, in one
// compare-and-set, so a claim another guard took over after the lease ran out is never overwritten.
func (m moved) SettleRepeat(record store.Repeat, lease time.Time) (bool, error) {
	was, held, err := m.pending(record.Scope, record.Key, lease)
	if err != nil || !held {
		return false, err
	}
	value, _ := json.Marshal(repeatDoc{Digest: record.Digest, RunID: record.RunID})
	return m.desk.Swap(context.Background(), m.key(record.Scope, record.Key), was,
		&Item{Value: value, ExpiresAt: record.Expires})
}

// ForgetRepeat drops a pending claim only while it is the claim with the lease given, in one compare-and-set.
func (m moved) ForgetRepeat(scope, key string, lease time.Time) error {
	was, held, err := m.pending(scope, key, lease)
	if err != nil || !held {
		return err
	}
	_, err = m.desk.Swap(context.Background(), m.key(scope, key), was, nil)
	return err
}

// TakeToken counts a call in its caller's fixed window: the window is burst intervals long and lets burst calls
// through, the same allowance as the bucket it replaces. A caller may pass up to twice the allowance across a window
// edge, the documented cost of one counter per window.
func (m moved) TakeToken(take store.Take) (store.Taken, error) {
	window := time.Duration(max(1, take.Burst)) * max(take.Interval, time.Nanosecond)
	start := take.Now.Truncate(window)
	ends := start.Add(window)
	sum := sha256.Sum256([]byte(take.ID))
	name := hex.EncodeToString(sum[:]) + "@" + start.UTC().Format(time.RFC3339Nano)
	key := Key{Tenant: m.tenant, Kind: RateLimit, Name: name}
	var count int64
	var err error
	if take.Spend {
		count, err = m.desk.Increment(context.Background(), key, 1, ends)
	} else {
		var held Item
		held, _, err = m.desk.Get(context.Background(), key)
		count = held.Count + 1
	}
	if err != nil {
		return store.Taken{}, err
	}
	if count > int64(take.Burst) {
		return store.Taken{Wait: ends.Sub(take.Now)}, nil
	}
	return store.Taken{OK: true}, nil
}
