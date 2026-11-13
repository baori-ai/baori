package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// inputKeyFile is the file beside the store file that holds the key a run input is sealed under while
// BAORI_MEMORY_KEY is unset. It sits in the store's folder, which .gitignore lists, so it is never committed.
const inputKeyFile = "input.key"

// sealable is a durable store that seals the run inputs it keeps.
type sealable interface {
	SealInputs(sealer sqlstore.InputSealer)
}

// sealInputs seals every run input the durable store keeps from now on, under a key derived from BAORI_MEMORY_KEY
// when it is set in live mode and from the key file beside the store otherwise, so a restarted guard opens what it
// sealed. Fakes mode never loads the key, as memory does not.
func sealInputs(s serving, st sealable) error {
	root, err := inputRoot(s)
	if err != nil {
		return fmt.Errorf("guard serve: %w", err)
	}
	sealer, err := memoryrules.NewSealer(memoryrules.Derive(root).Input, rand.Reader)
	if err != nil {
		return fmt.Errorf("guard serve: %w", err)
	}
	st.SealInputs(sealer)
	return nil
}

func inputRoot(s serving) ([]byte, error) {
	if liveKeyed(s) {
		return memoryrules.LiveKey(s.env)
	}
	return fileKey(filepath.Join(filepath.Dir(filepath.Clean(s.options.store)), inputKeyFile))
}

// fileKey reads the key file, or makes it with fresh random bytes readable by its owner only when there is none.
func fileKey(path string) ([]byte, error) {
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

// liveKeyed says whether this guard seals under BAORI_MEMORY_KEY: in live mode, when it is set.
func liveKeyed(s serving) bool {
	return s.options.mode == engine.ModeLive && s.env != nil && s.env(memoryrules.KeyEnv) != ""
}
