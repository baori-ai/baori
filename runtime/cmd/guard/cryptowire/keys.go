package cryptowire

import (
	"context"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/envimport"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

// MemoryRing is the ring memory values seal and open under (one material per key id): a tagged value opens under
// the key store key its tag names and seals under the current memory key, with the stored bytes as they are; a
// value sealed before the tag opens under the sealing key the guard derived from each environment memory key, which
// carries its own id and is never written into a tag.
func (w *Wired) MemoryRing() cryptojob.KeyRing {
	return memoryRing{KeyRing: keystore.Ring(w.Store, keystore.PurposeMemorySeal), env: w.env, now: w.now}
}

type memoryRing struct {
	cryptojob.KeyRing
	env func(string) string
	now func() time.Time
}

// Current gives the memory key current on the guard's own clock, the one its rotation announces keys by.
func (r memoryRing) Current(time.Time) (cryptojob.SecretKey, error) {
	return r.KeyRing.Current(r.now())
}

// Legacy gives the derived sealing keys of the environment memory keys: live, previous, then older in list order.
func (r memoryRing) Legacy() []cryptojob.SecretKey {
	var out []cryptojob.SecretKey
	for i, root := range environmentRoots(r.env) {
		if root == nil {
			continue
		}
		keys, err := memory.Derive(root)
		if err != nil {
			continue
		}
		k, err := sealing.NewKey(legacyID(i), keys.Seal)
		if err == nil {
			out = append(out, k)
		}
	}
	return out
}

// legacyID is the id a derived legacy key is held under in this process; a legacy value names no key, so it is never
// written anywhere.
func legacyID(i int) cryptojob.KeyID {
	switch i {
	case 0:
		return "s1:env-live.legacy"
	case 1:
		return "s1:env-previous.legacy"
	}
	return cryptojob.KeyID(fmt.Sprintf("s1:env-older-%d.legacy", i-1))
}

// environmentRoots reads the environment memory keys in import order: live, previous, then older. A key that is not
// set or not readable is nil; envimport refused a broken one at start.
func environmentRoots(env func(string) string) [][]byte {
	live, _ := memory.LiveKey(env)
	previous, _ := memory.PreviousKey(env)
	older, _ := memory.OlderKeys(env)
	if live == nil {
		return nil
	}
	return append([][]byte{live, previous}, older...)
}

// DigestKey gives the subject digest key of a memory key (rotation.DigestKeyOf): derived from the environment key for
// an s1:env-* id, and through Derived for a key the schedule made.
func (w *Wired) DigestKey(id cryptojob.KeyID) ([]byte, error) {
	roots := environmentRoots(w.env)
	for i, envID := range []cryptojob.KeyID{"s1:env-live", "s1:env-previous"} {
		if id == envID && i < len(roots) && roots[i] != nil {
			return digestKeyOf(roots[i])
		}
	}
	for n := 1; n+1 < len(roots); n++ {
		if id == envimport.OlderID(n) {
			return digestKeyOf(roots[n+1])
		}
	}
	if w.Derived != nil {
		return w.storedDigestKey(id)
	}
	return nil, notAvailable(id)
}

// storedDigestKey gives the subject digest key of a key the schedule made, derived through Derived so its material
// stays on the key store's side; a derivation that cannot run gives its own refusal.
func (w *Wired) storedDigestKey(id cryptojob.KeyID) ([]byte, error) {
	k, err := w.Store.Get(context.Background(), id)
	if err != nil {
		return nil, err
	}
	var refused error
	key := w.Derived(k, func(m []byte) []byte {
		keys, err := memory.Derive(m)
		refused = err
		return keys.Digest
	})
	if refused != nil {
		return nil, refused
	}
	if key == nil {
		return nil, notAvailable(id)
	}
	return key, nil
}

// notAvailable says a memory key's subject digest key cannot be had in this build, naming the key id only.
func notAvailable(id cryptojob.KeyID) error {
	return fmt.Errorf("the subject digest key of memory key %s is not available in this build: %w", id,
		cryptojob.ErrKeyNotFound)
}

// SealerKeyed says the memory sealer seals under MemoryRing, so the re-lock sweep may move values; until it does, the
// sweep stays off, since values it re-sealed would not open under a sealer that derives its own key.
func (w *Wired) SealerKeyed() { w.keyed = true }

// digestKeyOf gives the subject digest key of a memory key's root, or the derivation's refusal.
func digestKeyOf(root []byte) ([]byte, error) {
	keys, err := memory.Derive(root)
	if err != nil {
		return nil, err
	}
	return keys.Digest, nil
}
