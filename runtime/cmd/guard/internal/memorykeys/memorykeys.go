// Package memorykeys holds the keys the guard derives from a memory key, and the run input key file beside the store.
package memorykeys

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
)

// SealedUnder gives a store the two keys derived from its memory key: one seals personal fields, one digests subjects.
func SealedUnder(store *memorystep.Store, root []byte) (*memorystep.Store, error) {
	keys, err := memoryrules.Derive(root)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	sealer, err := memoryrules.NewSealer(keys.Seal, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	store.Key, store.Sealer = keys.Digest, sealer
	return store, nil
}

// Pair gives the key label derives from the live root and, when there is one, from the previous root, with the
// error reading the previous root gave; a derivation that cannot run gives its refusal and no key.
func Pair(label func(memoryrules.Keys) []byte, live, previous []byte, read error) ([]byte, []byte, error) {
	roots := [][]byte{live}
	if previous != nil && read == nil {
		roots = append(roots, previous)
	}
	keys, err := Labelled(label, roots)
	if err != nil {
		return nil, nil, err
	}
	if len(keys) == 1 {
		return keys[0], nil, read
	}
	return keys[0], keys[1], read
}

// Labelled gives the key label derives from each memory key root, in order, or the derivation's refusal.
func Labelled(label func(memoryrules.Keys) []byte, roots [][]byte) ([][]byte, error) {
	out := make([][]byte, 0, len(roots))
	for _, root := range roots {
		keys, err := memoryrules.Derive(root)
		if err != nil {
			return nil, err
		}
		out = append(out, label(keys))
	}
	return out, nil
}

// InputKeyFile is the file beside the store file that holds the key a run input is sealed under while
// BAORI_MEMORY_KEY is unset. It sits in the store's folder, which .gitignore lists, so it is never committed.
const InputKeyFile = "input.key"

// FileKey reads the key file, or makes it with fresh random bytes readable by its owner only when there is none.
func FileKey(path string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return madeKey(path)
	}
	if err != nil {
		return nil, fmt.Errorf("the run input key in %s cannot be read: %w", path, err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("the run input key in %s is not 32 bytes as 64 hex digits; restore it, since the "+
			"stored run inputs open only under it", path)
	}
	return key, nil
}

func madeKey(path string) ([]byte, error) {
	key, err := memoryrules.SessionKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("the run input key cannot be kept in %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(key)+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("the run input key cannot be kept in %s: %w", path, err)
	}
	return key, nil
}

// The key ids a run input is sealed under: its key is derived from the memory key for run inputs, so it never shares
// the memory key's id (one material per key id).
const (
	InputLiveKeyID     cryptojob.KeyID = "s1:input-live"
	InputPreviousKeyID cryptojob.KeyID = "s1:input-previous"
)
