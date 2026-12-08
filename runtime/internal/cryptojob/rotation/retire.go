package rotation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// MaxOlderKeys is how many memory keys older than the current one subject show and erasure still search under.
const MaxOlderKeys = memory.MaxOlderKeys

// ErrInUse marks a memory key that cannot be retired: a sealed value still names it, or it is the current key.
var ErrInUse = errors.New("the memory key is still in use")

// FinalPass pages through every target and counts the sealed values under each key id; a value sealed before the
// sealed-format header counts under LegacyKey. It saves the key ids it found in the progress record, so start-up
// can check the key store still holds each (FR-18).
func FinalPass(ctx context.Context, d wire.Driver, targets []Target, now time.Time) (map[cryptojob.KeyID]int, error) {
	counts := map[cryptojob.KeyID]int{}
	for _, t := range targets {
		after := ""
		for {
			page, err := d.ScanRelock(ctx, wire.RelockScan{
				Tenant: t.Tenant, Memory: t.Memory, Kind: t.Kind, After: after, Limit: wire.MaxRelockLimit,
			})
			if err != nil {
				return nil, err
			}
			for _, record := range page.Records {
				sealedKeys(record, counts)
			}
			if page.Done {
				break
			}
			after = page.Next
		}
	}
	p, err := LoadProgress(ctx, d)
	if err != nil {
		return nil, err
	}
	p.KeyIDs = slices.Sorted(maps.Keys(counts))
	return counts, p.save(ctx, d, now)
}

// Retirement retires one old memory key.
type Retirement struct {
	Store   keystore.Store
	Driver  wire.Driver
	Targets []Target
	Now     func() time.Time
	Log     *slog.Logger
}

// Retire marks a memory key retired (valid-to only) once a final pass counts no value under it. It refuses the
// current key, and a key imported from the environment while any value has no header, since such a value names no
// key.
func (r Retirement) Retire(ctx context.Context, id cryptojob.KeyID) error {
	now := r.Now()
	k, err := r.Store.Get(ctx, id)
	if err != nil {
		return err
	}
	if k.Purpose != keystore.PurposeMemorySeal {
		return fmt.Errorf("%w: key %s is not a memory key", ErrInUse, id)
	}
	current, err := r.Store.Current(ctx, keystore.PurposeMemorySeal, now)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(current, func(c keystore.Key) bool { return c.ID == id }) {
		return fmt.Errorf("%w: key %s is the current memory key; add and announce a newer one first", ErrInUse, id)
	}
	counts, err := FinalPass(ctx, r.Driver, r.Targets, now)
	if err != nil {
		return err
	}
	left := counts[id]
	if strings.HasPrefix(string(id), keystore.EnvPrefix) {
		left += counts[LegacyKey]
	}
	if left > 0 {
		return fmt.Errorf("%w: %d sealed values still use key %s; let the re-lock sweep finish, then retire it again",
			ErrInUse, left, id)
	}
	if err := r.Store.MarkRetired(ctx, id, now); err != nil {
		return err
	}
	logKey(r.Log, EventRetired, id, k.Algorithm)
	return nil
}

// Kept gives the memory keys subject show and erasure search under, newest first: the current key and up to
// MaxOlderKeys older ones, retired or not, since a subject digest made under an older key stays in the store until
// the subject is re-keyed. A key not yet announced has digested nothing and is left out.
func Kept(ctx context.Context, store keystore.Store, now time.Time) ([]keystore.Entry, error) {
	entries, err := store.List(ctx, keystore.PurposeMemorySeal)
	if err != nil {
		return nil, err
	}
	entries = slices.DeleteFunc(entries, func(e keystore.Entry) bool {
		return e.AnnounceAt == nil || e.AnnounceAt.After(now)
	})
	slices.SortStableFunc(entries, func(a, b keystore.Entry) int { return b.ValidFrom.Compare(a.ValidFrom) })
	return entries[:min(len(entries), 1+MaxOlderKeys)], nil
}

// DigestKeyOf gives the subject digest key of a memory key, made from its material by the wiring
// (the Digest of memory.Derive(root)), so the key's material never leaves the key store's side.
type DigestKeyOf func(id cryptojob.KeyID) ([]byte, error)

// Subjects gives a subject as digested under each kept memory key, newest first, each digest once.
func Subjects(ctx context.Context, store keystore.Store, digestKey DigestKeyOf, now time.Time, tenant, kind,
	id string,
) ([]wire.Subject, error) {
	kept, err := Kept(ctx, store, now)
	if err != nil {
		return nil, err
	}
	var out []wire.Subject
	for _, e := range kept {
		key, err := digestKey(e.ID)
		if err != nil {
			return nil, err
		}
		digest, err := memory.Digest(key, kind, id)
		if err != nil {
			return nil, err
		}
		subject := wire.Subject{Tenant: tenant, SubjectKind: kind, SubjectDigest: digest}
		if !slices.Contains(out, subject) {
			out = append(out, subject)
		}
	}
	return out, nil
}

// Find lists a subject's records under every digest Subjects gave: what subject show reads.
func Find(ctx context.Context, d wire.Driver, subjects []wire.Subject) ([]wire.Record, error) {
	var found []wire.Record
	for _, subject := range subjects {
		records, err := d.ListSubject(ctx, subject)
		if err != nil {
			return nil, err
		}
		found = append(found, records...)
	}
	return found, nil
}

// Erase deletes a subject's records under every digest Subjects gave, and says how many it removed.
func Erase(ctx context.Context, d wire.Driver, subjects []wire.Subject) (int, error) {
	removed := 0
	for _, subject := range subjects {
		n, err := d.DeleteSubject(ctx, subject)
		removed += n
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// Rekey moves a record found under an older subject digest to the current one in one transaction (Put.Replaces):
// its sealed values are sealed again under the current key, bound to the new digest. When a record under the new
// digest already exists, it is newer and wins, and the old record is still removed.
func Rekey(ctx context.Context, d wire.Driver, ring cryptojob.KeyRing, now time.Time, record wire.Record,
	digest string,
) (wire.PutResult, error) {
	to := record.Key
	to.SubjectDigest = digest
	body, err := rekeyed(record, to, ring, now)
	if err != nil {
		return wire.PutResult{}, err
	}
	from := record.Key
	return d.PutIfVersion(ctx, wire.Put{Key: to, Expires: record.Expires, Body: body, Replaces: &from})
}
