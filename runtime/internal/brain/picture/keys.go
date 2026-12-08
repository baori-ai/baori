// Package picture is the Brain's picture in front of its tables: personal key values kept only as keyed digests under
// a per-tenant key that is sealed with the memory key and kept apart from the digests, and the intake tick that files
// the queued happenings in pages. Nothing here calls a model.
package picture

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

const (
	tenantKeySize = 32
	digestPrefix  = "hmac-sha256:"
	sealContext   = "baori brain picture tenant key v1\x00"
)

// Vault keeps each tenant's sealed key apart from the digests it makes. It holds the key only in its sealed form.
type Vault interface {
	// Sealed gives the tenant's sealed key, and false when none was kept.
	Sealed(ctx context.Context, tenant string) (string, bool, error)
	Keep(ctx context.Context, tenant, sealed string) error
}

// MemoryVault is a Vault held in this process, for tests and a dev session.
type MemoryVault struct {
	mu   sync.Mutex
	held map[string]string
}

// Sealed gives the tenant's sealed key.
func (v *MemoryVault) Sealed(_ context.Context, tenant string) (string, bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	sealed, found := v.held[tenant]
	return sealed, found, nil
}

// Keep keeps the tenant's sealed key.
func (v *MemoryVault) Keep(_ context.Context, tenant, sealed string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.held == nil {
		v.held = map[string]string{}
	}
	v.held[tenant] = sealed
	return nil
}

// Keyring makes the digests of personal key values. Each tenant has its own random key, made on first use, sealed with
// the memory key and kept in the vault; the key is held open in memory only.
type Keyring struct {
	sealer *memory.Sealer
	vault  Vault
	random io.Reader
	mu     sync.Mutex
	open   map[string][]byte
}

// NewKeyring gives a keyring that seals with the sealer's memory key and keeps sealed tenant keys in the vault.
func NewKeyring(sealer *memory.Sealer, vault Vault, random io.Reader) *Keyring {
	return &Keyring{sealer: sealer, vault: vault, random: random, open: map[string][]byte{}}
}

func (k *Keyring) keyOf(ctx context.Context, tenant string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if key, held := k.open[tenant]; held {
		return key, nil
	}
	bound := []byte(sealContext + tenant)
	sealed, found, err := k.vault.Sealed(ctx, tenant)
	if err != nil {
		return nil, fmt.Errorf("reading the sealed tenant key: %w", err)
	}
	var key []byte
	if found {
		key, err = k.opened(sealed, bound)
	} else {
		key, err = k.made(ctx, tenant, bound)
	}
	if err != nil {
		return nil, err
	}
	k.open[tenant] = key
	return key, nil
}

func (k *Keyring) opened(sealed string, bound []byte) ([]byte, error) {
	opened, err := k.sealer.OpenValue(sealed, bound)
	if err != nil {
		return nil, fmt.Errorf("the sealed tenant key does not open under the memory key: %w", err)
	}
	text, _ := opened.(string)
	key, err := hex.DecodeString(text)
	if err != nil || len(key) != tenantKeySize {
		return nil, errors.New("the sealed tenant key is not a key")
	}
	return key, nil
}

func (k *Keyring) made(ctx context.Context, tenant string, bound []byte) ([]byte, error) {
	key := make([]byte, tenantKeySize)
	if _, err := io.ReadFull(k.random, key); err != nil {
		return nil, fmt.Errorf("a tenant key cannot be made: %w", err)
	}
	sealed, err := k.sealer.SealValue(hex.EncodeToString(key), bound)
	if err != nil {
		return nil, fmt.Errorf("a tenant key cannot be sealed: %w", err)
	}
	if err = k.vault.Keep(ctx, tenant, sealed); err != nil {
		return nil, fmt.Errorf("keeping the sealed tenant key: %w", err)
	}
	return key, nil
}

// Digest is what the picture keeps of a personal key value: the HMAC-SHA256 of its name and value under the tenant's
// key, so one value has one digest in a tenant and the value cannot be read back. It is the keyedDigest job,
// byte-identical to the HMAC-SHA256 it always was.
func (k *Keyring) Digest(ctx context.Context, tenant, name, value string) (string, error) {
	key, err := k.keyOf(ctx, tenant)
	if err != nil {
		return "", err
	}
	tag, err := cryptojob.KeyedDigest(cryptojob.RawSecret(key), []byte(name+"\x00"+value))
	if err != nil {
		return "", fmt.Errorf("the picture digest of tenant %s: %w", tenant, err)
	}
	return digestPrefix + hex.EncodeToString(tag), nil
}
