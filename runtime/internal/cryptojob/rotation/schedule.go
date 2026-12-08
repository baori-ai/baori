// Package rotation changes Baori's own keys on the suite's schedule and moves sealed memory values to the newest
// memory key (FR-26..FR-29, FR-56, chief ruling C14).
//
// The schedule adds a new server-signing generation every rotation.serverKey and a new memory key every
// rotation.memoryKey, each announced ahead of use; the key store keeps every old public key with its dates. The
// re-lock sweep pages through the memory store, re-seals every value still under an older key through PutIfVersion,
// and saves its cursor in the store, so a restart loses and double-seals nothing. An old memory key is retired only
// after a final pass counts no value under it. Every log line carries key ids, algorithms, events and counts only.
package rotation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// DefaultAnnounceLead is how long a new key waits between being added and being used: long enough for every replica
// and peer to see it first.
const DefaultAnnounceLead = 7 * 24 * time.Hour

// The key change events a log line names (FR-29).
const (
	EventAdded     = "added"
	EventAnnounced = "announced"
	EventFirstUsed = "first used"
	EventRetired   = "retired"
)

// Schedule adds keys when they fall due. Its clock is injected, so a test walks it through the days.
type Schedule struct {
	Store keystore.Store
	// Suite gives the change periods; pass the stricter copy when the customer set shorter ones.
	Suite *suite.Suite
	Now   func() time.Time
	// Random is the source of new key material; nil reads crypto/rand.
	Random io.Reader
	// AnnounceLead is the wait before a new key is used; zero reads DefaultAnnounceLead.
	AnnounceLead time.Duration
	Log          *slog.Logger

	mu       sync.Mutex
	lastTick time.Time
	used     map[keystore.Purpose][]cryptojob.KeyID
}

// Added is one key the schedule added.
type Added struct {
	Purpose    keystore.Purpose
	ID         cryptojob.KeyID
	Algorithm  string
	Generation string
	AnnounceAt time.Time
}

// Tick adds a key to each purpose whose newest key is a full period old, and logs the keys announced and first used
// since the last tick. However far the clock jumped, a purpose gains at most one key per tick, and a second tick
// sees the key the first one added, so two ticks never add two.
func (s *Schedule) Tick(ctx context.Context) ([]Added, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now()
	var added []Added
	for _, p := range []keystore.Purpose{keystore.PurposeServerSigning, keystore.PurposeMemorySeal} {
		entries, err := s.Store.List(ctx, p)
		if err != nil {
			return added, err
		}
		s.observe(ctx, p, entries, now)
		if !s.due(p, entries, now) {
			continue
		}
		keys, err := s.add(ctx, p, now)
		added = append(added, keys...)
		if err != nil {
			return added, err
		}
	}
	s.lastTick = now
	return added, nil
}

// First adds the first server-signing generation, announced at once, when the store holds none: nothing has seen
// this server's locks yet, so there is nothing to wait for. A store that holds one is left as it is.
func (s *Schedule) First(ctx context.Context) ([]Added, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.Store.List(ctx, keystore.PurposeServerSigning)
	if err != nil || len(entries) > 0 {
		return nil, err
	}
	now := s.Now()
	return s.addGeneration(ctx, now, now)
}

// period is the change period of a purpose.
func (s *Schedule) period(p keystore.Purpose) time.Duration {
	if p == keystore.PurposeServerSigning {
		return s.Suite.Rotation.ServerKey
	}
	return s.Suite.Rotation.MemoryKey
}

// due says whether the newest key of a purpose, announced or not, is a full period old. A purpose with no key yet is
// never due: its first key comes from start-up, not the schedule.
func (s *Schedule) due(p keystore.Purpose, entries []keystore.Entry, now time.Time) bool {
	every := s.period(p)
	if len(entries) == 0 || every <= 0 {
		return false
	}
	newest := slices.MaxFunc(entries, func(a, b keystore.Entry) int { return a.ValidFrom.Compare(b.ValidFrom) })
	return !now.Before(newest.ValidFrom.Add(every))
}

// observe logs each key whose announce time passed since the last tick, and the current keys when they changed. The
// first tick after a start only learns what is current.
func (s *Schedule) observe(ctx context.Context, p keystore.Purpose, entries []keystore.Entry, now time.Time) {
	if !s.lastTick.IsZero() {
		for _, e := range entries {
			if e.AnnounceAt != nil && e.AnnounceAt.After(s.lastTick) && !e.AnnounceAt.After(now) {
				logKey(s.Log, EventAnnounced, e.ID, e.Algorithm)
			}
		}
	}
	current, err := s.Store.Current(ctx, p, now)
	if err != nil {
		return
	}
	s.firstUsed(p, current)
}

// firstUsed logs each current key the last tick did not see in use.
func (s *Schedule) firstUsed(p keystore.Purpose, current []keystore.Key) {
	ids := make([]cryptojob.KeyID, 0, len(current))
	for _, k := range current {
		ids = append(ids, k.ID)
	}
	if s.used == nil {
		s.used = map[keystore.Purpose][]cryptojob.KeyID{}
	}
	before, seen := s.used[p]
	s.used[p] = ids
	for _, k := range current {
		if seen && !slices.Contains(before, k.ID) {
			logKey(s.Log, EventFirstUsed, k.ID, k.Algorithm)
		}
	}
}

func (s *Schedule) lead() time.Duration {
	if s.AnnounceLead > 0 {
		return s.AnnounceLead
	}
	return DefaultAnnounceLead
}

func (s *Schedule) random() io.Reader {
	if s.Random != nil {
		return s.Random
	}
	return rand.Reader
}

func (s *Schedule) add(ctx context.Context, p keystore.Purpose, now time.Time) ([]Added, error) {
	at := now.Add(s.lead())
	if p == keystore.PurposeServerSigning {
		return s.addGeneration(ctx, now, at)
	}
	k, err := s.addMemoryKey(ctx, now, at)
	if err != nil {
		return nil, err
	}
	return []Added{k}, nil
}

// addGeneration adds one server-signing generation: a key for each long-lived signing algorithm of the suite.
func (s *Schedule) addGeneration(ctx context.Context, now, at time.Time) ([]Added, error) {
	generation := "g" + now.UTC().Format("20060102.150405")
	var added []Added
	for _, alg := range s.Suite.Signing.LongLived {
		k, material, err := cryptojob.NewSigningKey(suite.JobSignLongLived, alg, generation, s.random())
		if err != nil {
			return added, err
		}
		e := keystore.Entry{
			ID: k.ID(), Algorithm: alg, Purpose: keystore.PurposeServerSigning, Generation: generation,
			ValidFrom: now, AnnounceAt: &at, Public: k.Public().Bytes,
		}
		if err := s.Store.Add(ctx, e, material); err != nil {
			return added, err
		}
		logKey(s.Log, EventAdded, e.ID, alg)
		added = append(added, Added{
			Purpose: e.Purpose, ID: e.ID, Algorithm: alg, Generation: generation, AnnounceAt: at,
		})
	}
	return added, nil
}

// addMemoryKey adds one memory key of the suite's sealing cipher under a random s1: id.
func (s *Schedule) addMemoryKey(ctx context.Context, now, at time.Time) (Added, error) {
	alg := s.Suite.Sealing.Cipher
	d, _ := driver.Lookup(alg)
	sealer, ok := d.(driver.SealDriver)
	if !ok {
		return Added{}, &cryptojob.Refusal{
			Job: suite.JobSeal, Reason: alg + " has no sealing driver in this build", Err: cryptojob.ErrUnknownAlgorithm,
		}
	}
	label := make([]byte, 12)
	material := make([]byte, sealer.KeySize())
	if _, err := io.ReadFull(s.random(), label); err != nil {
		return Added{}, fmt.Errorf("a new memory key cannot be made: %w", err)
	}
	if _, err := io.ReadFull(s.random(), material); err != nil {
		return Added{}, fmt.Errorf("a new memory key cannot be made: %w", err)
	}
	id := cryptojob.KeyID("s1:" + hex.EncodeToString(label))
	e := keystore.Entry{
		ID: id, Algorithm: alg, Purpose: keystore.PurposeMemorySeal, Generation: string(id), ValidFrom: now,
		AnnounceAt: &at,
	}
	if err := s.Store.Add(ctx, e, material); err != nil {
		return Added{}, err
	}
	logKey(s.Log, EventAdded, id, alg)
	return Added{Purpose: e.Purpose, ID: id, Algorithm: alg, Generation: e.Generation, AnnounceAt: at}, nil
}

// logKey writes one key change: the event, the key id and the algorithm, nothing else.
func logKey(log *slog.Logger, event string, id cryptojob.KeyID, alg string) {
	if log == nil {
		return
	}
	log.Info("crypto key change", "event", event, "keyId", string(id), "algorithm", alg)
}
