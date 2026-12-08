// Package envimport brings the memory keys a deployment already holds in its environment into the key store on first
// start (FR-19): BAORI_MEMORY_KEY as s1:env-live, BAORI_MEMORY_KEY_PREVIOUS as s1:env-previous and each entry of
// BAORI_MEMORY_KEYS_OLDER as s1:env-older-<n>, read through memory.LiveKey, PreviousKey and OlderKeys unchanged. The
// live key is announced at once, so sealing goes on under it; the others only open what was sealed under them.
//
// A key already in the store under its id with the same material is skipped, so a restart or a second replica adds
// nothing; the same id with different material stops start-up in one sentence. Only ids and counts are reported.
package envimport

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

// The ids the environment keys are stored under.
const (
	LiveID     cryptojob.KeyID = keystore.EnvPrefix + "live"
	PreviousID cryptojob.KeyID = keystore.EnvPrefix + "previous"
)

// OlderID is the id of entry n, counted from 1, of BAORI_MEMORY_KEYS_OLDER.
func OlderID(n int) cryptojob.KeyID {
	return cryptojob.KeyID(keystore.EnvPrefix + "older-" + strconv.Itoa(n))
}

// Algorithm is the cipher the environment keys were and are used with.
const Algorithm = "aes-256-gcm"

// ErrDifferent stops start-up when an id already holds different material from the environment's key.
var ErrDifferent = errors.New("an environment memory key differs from the stored key of the same id")

// Result names the keys added and skipped, by id only.
type Result struct {
	Added   []cryptojob.KeyID
	Skipped []cryptojob.KeyID
}

type found struct {
	id        cryptojob.KeyID
	material  []byte
	announced bool
}

// Import reads the environment keys through secret and adds each one the store does not hold yet. With no
// BAORI_MEMORY_KEY set there is nothing to import, and the result is empty.
func Import(ctx context.Context, store keystore.Store, secret func(string) string, now time.Time) (Result, error) {
	keys, err := read(secret)
	if err != nil {
		return Result{}, err
	}
	result := Result{Added: []cryptojob.KeyID{}, Skipped: []cryptojob.KeyID{}}
	for _, k := range keys {
		added, err := add(ctx, store, k, now)
		if err != nil {
			return result, err
		}
		if added {
			result.Added = append(result.Added, k.id)
		} else {
			result.Skipped = append(result.Skipped, k.id)
		}
	}
	return result, nil
}

// read gives the environment memory keys to import. An unset live key is not an error: a deployment with no
// environment key has nothing to import.
func read(secret func(string) string) ([]found, error) {
	live, err := memory.LiveKey(secret)
	if err != nil {
		if strings.TrimSpace(secret(memory.KeyEnv)) == "" {
			return nil, nil
		}
		return nil, err
	}
	keys := []found{{id: LiveID, material: live, announced: true}}
	previous, err := memory.PreviousKey(secret)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		keys = append(keys, found{id: PreviousID, material: previous})
	}
	older, err := memory.OlderKeys(secret)
	if err != nil {
		return nil, err
	}
	for i, material := range older {
		keys = append(keys, found{id: OlderID(i + 1), material: material})
	}
	return keys, nil
}

func add(ctx context.Context, store keystore.Store, k found, now time.Time) (bool, error) {
	entry := keystore.Entry{
		ID: k.id, Algorithm: Algorithm, Purpose: keystore.PurposeMemorySeal, Generation: string(k.id),
		ValidFrom: now.UTC(),
	}
	if k.announced {
		at := now.UTC()
		entry.AnnounceAt = &at
	}
	err := store.Add(ctx, entry, k.material)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, keystore.ErrKeyExists) {
		return false, err
	}
	held, err := store.Get(ctx, k.id)
	if err != nil {
		return false, err
	}
	if !keystore.Holds(held, k.material) {
		return false, fmt.Errorf("%w: key %s in the store is not the key in the environment; "+
			"set the environment key back or start with the key store that matches it", ErrDifferent, k.id)
	}
	return false, nil
}
