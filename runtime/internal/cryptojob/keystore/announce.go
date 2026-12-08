package keystore

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	keymaterial "github.com/baori-ai/baori/runtime/internal/cryptojob/internal/material"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// The implementation of the store: Open builds it over any backend, so the announce gate and the choice of current
// key live here once. A backend answers a create on a known id with an error matching fs.ErrExist and a read of an
// unknown id with one matching fs.ErrNotExist; the store turns them into ErrKeyExists and cryptojob.ErrKeyNotFound.

//nolint:gochecknoinits // sets the seam's two hooks, as keystore.go says
func init() {
	openStore = func(b Backend) Store { return &store{backend: b} }
	ringOf = func(s Store, p Purpose) cryptojob.KeyRing { return &ring{store: s, purpose: p} }
}

// The marker kinds a backend appends after a key's record.
const (
	markAnnounce = "announce"
	markRetire   = "retire"
)

// EnvPrefix starts the ids of the keys envimport brings in from the environment; the ring tries them, in import
// order, on a value sealed before the sealed-format header existed.
const EnvPrefix = "s1:env-"

// record is what a backend stores once per key: the entry and its material. It never appears in a log or error.
type record struct {
	Version    int        `json:"v"`
	ID         string     `json:"id"`
	Algorithm  string     `json:"algorithm"`
	Purpose    Purpose    `json:"purpose"`
	Generation string     `json:"generation"`
	ValidFrom  time.Time  `json:"validFrom"`
	AnnounceAt *time.Time `json:"announceAt,omitempty"`
	Public     []byte     `json:"public,omitempty"`
	Material   []byte     `json:"material"`
}

// marker is an announce or retire time appended after the record.
type marker struct {
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
}

type store struct {
	backend Backend
}

// refusal names the key id and what to do, never material.
func refusal(id cryptojob.KeyID, reason string, err error) error {
	if id == "" {
		return fmt.Errorf("the key store refused: %s: %w", reason, err)
	}
	return fmt.Errorf("the key store refused key %s: %s: %w", id, reason, err)
}

var (
	errBadEntry  = errors.New("the key entry is not valid")
	errBadRecord = errors.New("the stored key record cannot be read")
	errMarked    = errors.New("the key already carries this marker")
)

func knownPurpose(p Purpose) bool {
	return slices.Contains([]Purpose{PurposeServerSigning, PurposeMemorySeal, PurposeLinkSeal, PurposeHeldSeal}, p)
}

// check validates a new entry against its material: a signing key must parse and carry its own k1: id and public
// key; a secret key id must fit the sealed header (EC-11).
func check(e *Entry, material []byte) error {
	if err := shape(*e, material); err != nil {
		return err
	}
	if e.Purpose != PurposeServerSigning {
		_, err := cryptojob.NewSecretKey(e.ID, e.Algorithm, material)
		return err
	}
	k, err := cryptojob.ParsePrivate(e.Algorithm, material, e.Generation)
	if err != nil {
		return refusal(e.ID, "the signing key does not parse as "+e.Algorithm, errBadEntry)
	}
	public := k.Public()
	if k.ID() != e.ID || (len(e.Public) > 0 && subtle.ConstantTimeCompare(public.Bytes, e.Public) != 1) {
		return refusal(e.ID, "the id or public key does not match the signing key", errBadEntry)
	}
	e.Public = public.Bytes
	return nil
}

// shape refuses an entry missing what every key needs.
func shape(e Entry, material []byte) error {
	switch {
	case e.ID == "" || e.Algorithm == "":
		return refusal(e.ID, "a key needs an id and an algorithm", errBadEntry)
	case !knownPurpose(e.Purpose):
		return refusal(e.ID, "the purpose "+strconv.Quote(string(e.Purpose))+" is not one the store knows", errBadEntry)
	case len(material) == 0:
		return refusal(e.ID, "a key needs its material", errBadEntry)
	case e.ValidTo != nil:
		return refusal(e.ID, "a new key cannot be added retired; add it, then mark it retired", errBadEntry)
	}
	return nil
}

func (s *store) Add(ctx context.Context, e Entry, material []byte) error {
	if err := check(&e, material); err != nil {
		return err
	}
	if e.ValidFrom.IsZero() {
		e.ValidFrom = time.Now().UTC()
	}
	body, err := json.Marshal(record{
		Version: 1, ID: string(e.ID), Algorithm: e.Algorithm, Purpose: e.Purpose, Generation: e.Generation,
		ValidFrom: e.ValidFrom, AnnounceAt: e.AnnounceAt, Public: e.Public, Material: material,
	})
	if err != nil {
		return refusal(e.ID, "the key record cannot be written", errBadEntry)
	}
	err = s.backend.Create(ctx, e.ID, body)
	switch {
	case errors.Is(err, fs.ErrExist):
		return refusal(e.ID, "it is already stored and a key is never replaced", ErrKeyExists)
	case err != nil:
		return refusal(e.ID, "the key could not be stored", err)
	}
	return nil
}

// Announce sets the time from which a key may sign or seal. A key carries one announce time; a second is refused.
func (s *store) Announce(ctx context.Context, id cryptojob.KeyID, at time.Time) error {
	k, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	switch {
	case k.AnnounceAt != nil:
		return refusal(id, "it is already announced", errMarked)
	case k.ValidTo != nil:
		return refusal(id, "it is retired, so it is never announced", errMarked)
	}
	return s.mark(ctx, id, markAnnounce, at)
}

// MarkRetired writes the key's valid-to time and nothing else: the key stays readable and listable.
func (s *store) MarkRetired(ctx context.Context, id cryptojob.KeyID, at time.Time) error {
	k, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if k.ValidTo != nil {
		return refusal(id, "it is already retired", errMarked)
	}
	return s.mark(ctx, id, markRetire, at)
}

func (s *store) mark(ctx context.Context, id cryptojob.KeyID, kind string, at time.Time) error {
	body, err := json.Marshal(marker{Kind: kind, At: at.UTC()})
	if err == nil {
		err = s.backend.Append(ctx, id, body)
	}
	if err != nil {
		return refusal(id, "the "+kind+" marker could not be written", err)
	}
	return nil
}

// Get reads a key and its markers. The earliest marker of each kind holds, so a race between two replicas settles the
// same way everywhere.
func (s *store) Get(ctx context.Context, id cryptojob.KeyID) (Key, error) {
	body, markers, err := s.backend.Read(ctx, id)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Key{}, refusal(id, "it is not in the key store; restore the key folder or secrets", cryptojob.ErrKeyNotFound)
	case err != nil:
		return Key{}, refusal(id, "it could not be read", err)
	}
	var r record
	if err := json.Unmarshal(body, &r); err != nil || r.ID != string(id) || len(r.Material) == 0 {
		return Key{}, refusal(id, "its stored record is damaged", errBadRecord)
	}
	e := Entry{
		ID: id, Algorithm: r.Algorithm, Purpose: r.Purpose, Generation: r.Generation, ValidFrom: r.ValidFrom,
		AnnounceAt: r.AnnounceAt, Public: r.Public,
	}
	for _, raw := range markers {
		var m marker
		if json.Unmarshal(raw, &m) != nil {
			return Key{}, refusal(id, "one of its stored markers is damaged", errBadRecord)
		}
		switch m.Kind {
		case markAnnounce:
			e.AnnounceAt = earliest(e.AnnounceAt, m.At)
		case markRetire:
			e.ValidTo = earliest(e.ValidTo, m.At)
		}
	}
	return Key{Entry: e, material: r.Material}, nil
}

func earliest(held *time.Time, at time.Time) *time.Time {
	if held == nil || at.Before(*held) {
		return &at
	}
	return held
}

func (s *store) keys(ctx context.Context, p Purpose) ([]Key, error) {
	ids, err := s.backend.IDs(ctx)
	if err != nil {
		return nil, refusal("", "the key ids could not be listed", err)
	}
	out := make([]Key, 0, len(ids))
	for _, id := range ids {
		k, err := s.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if k.Purpose == p {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b Key) int {
		if c := a.ValidFrom.Compare(b.ValidFrom); c != 0 {
			return c
		}
		return strings.Compare(string(a.ID), string(b.ID))
	})
	return out, nil
}

// List gives every key of a purpose, retired ones too, oldest first, without material.
func (s *store) List(ctx context.Context, p Purpose) ([]Entry, error) {
	keys, err := s.keys(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(keys))
	for _, k := range keys {
		out = append(out, k.Entry)
	}
	return out, nil
}

func usable(k Key, now time.Time) bool {
	return k.announced(now) && (k.ValidTo == nil || now.Before(*k.ValidTo))
}

// Current gives the newest announced, unretired generation, one key per algorithm. The newest generation is the one
// announced last; a key announced in the future is never chosen.
func (s *store) Current(ctx context.Context, p Purpose, now time.Time) ([]Key, error) {
	keys, err := s.keys(ctx, p)
	if err != nil {
		return nil, err
	}
	newest := newestOf(keys, now)
	if newest == nil {
		return nil, refusal("", "no "+string(p)+" key is announced and unretired; add and announce one",
			cryptojob.ErrKeyNotFound)
	}
	byAlgorithm := map[string]Key{}
	for _, k := range keys {
		held, seen := byAlgorithm[k.Algorithm]
		if usable(k, now) && k.Generation == newest.Generation && (!seen || !k.AnnounceAt.Before(*held.AnnounceAt)) {
			byAlgorithm[k.Algorithm] = k
		}
	}
	out := make([]Key, 0, len(byAlgorithm))
	for _, alg := range slices.Sorted(maps.Keys(byAlgorithm)) {
		out = append(out, byAlgorithm[alg])
	}
	return out, nil
}

// newestOf gives the usable key announced last, nil when none is usable.
func newestOf(keys []Key, now time.Time) *Key {
	var newest *Key
	for i := range keys {
		k := &keys[i]
		if usable(*k, now) && (newest == nil || !k.AnnounceAt.Before(*newest.AnnounceAt)) {
			newest = k
		}
	}
	return newest
}

// Holds says whether a key's material equals the given bytes, compared in constant time, so envimport can tell a
// re-run from a different key under the same id without the material leaving the store.
func Holds(k Key, material []byte) bool {
	return len(k.material) > 0 && subtle.ConstantTimeCompare(k.material, material) == 1
}

// ForExport gives a copy of a key's material sealed for the presence-gated key export (FR-36). Only the export can
// open it: the material package it lives in is internal to the crypto jobs, and its test allows no importer but the
// key store and the export. The caller writes it to the owner-only export file and nowhere else.
func (k Key) ForExport() keymaterial.Held { return keymaterial.Hold(k.material) }

// DerivedFrom gives what derive makes from a copy of a key's material, such as the subject digest key of a memory
// key (the Digest of memory.Derive(root)), so the material itself never leaves the store's side. It is nil for a key
// with no material.
func DerivedFrom(k Key, derive func(material []byte) []byte) []byte {
	if len(k.material) == 0 || derive == nil {
		return nil
	}
	return derive(append([]byte(nil), k.material...))
}

// ring is the key ring of one purpose over a store. The store is asked on each use, so a key announced or retired by
// another replica is seen without a restart.
type ring struct {
	store   Store
	purpose Purpose
}

func (r *ring) Current(now time.Time) (cryptojob.SecretKey, error) {
	keys, err := r.store.Current(context.Background(), r.purpose, now)
	if err != nil {
		return nil, err
	}
	chosen := keys[0]
	if s, err := suite.Load(); err == nil {
		for _, k := range keys {
			if k.Algorithm == s.Sealing.Cipher {
				chosen = k
			}
		}
	}
	return chosen.Secret(now, false)
}

func (r *ring) ByID(id cryptojob.KeyID) (cryptojob.SecretKey, error) {
	k, err := r.store.Get(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if k.Purpose != r.purpose {
		return nil, refusal(id, "it is a "+string(k.Purpose)+" key, not a "+string(r.purpose)+" key",
			cryptojob.ErrKeyNotFound)
	}
	return k.Secret(time.Time{}, true)
}

// Legacy gives the keys imported from the environment, live first, then previous, then older in list order: the keys
// a value sealed before the header existed was sealed under.
func (r *ring) Legacy() []cryptojob.SecretKey {
	entries, err := r.store.List(context.Background(), r.purpose)
	if err != nil {
		return nil
	}
	entries = slices.DeleteFunc(entries, func(e Entry) bool { return !strings.HasPrefix(string(e.ID), EnvPrefix) })
	slices.SortStableFunc(entries, func(a, b Entry) int { return envRank(a.ID) - envRank(b.ID) })
	out := make([]cryptojob.SecretKey, 0, len(entries))
	for _, e := range entries {
		k, err := r.ByID(e.ID)
		if err == nil {
			out = append(out, k)
		}
	}
	return out
}

// envRank orders the environment labels: live, previous, then older-1, older-2 and on.
func envRank(id cryptojob.KeyID) int {
	label := strings.TrimPrefix(string(id), EnvPrefix)
	switch label {
	case "live":
		return 0
	case "previous":
		return 1
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(label, "older-")); err == nil && n > 0 {
		return 1 + n
	}
	return 1 << 20
}
