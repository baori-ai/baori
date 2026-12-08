package keystore

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	keymaterial "github.com/baori-ai/baori/runtime/internal/cryptojob/internal/material"
)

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
