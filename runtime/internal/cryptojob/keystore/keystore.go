// Package keystore keeps Baori's own keys (FR-45). It is add only (D173): a key is added, announced, and later
// marked retired by writing its valid-to time; nothing deletes, replaces or overwrites a key, so old public keys
// stay listable. A key is used for signing or sealing only after its announce time; opening may use any known key.
//
// Backends (filestore, awssm) store bytes only. The announce gate and the choice of current key live once, in the
// Store that Open builds over a Backend, never per backend. Open and Ring ask openStore and ringOf, which the
// implementation in this package sets from its init function; until then they answer ErrNotBuilt.
package keystore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// Purpose says what a key is for.
type Purpose string

// The key purposes.
const (
	PurposeServerSigning Purpose = "server-signing"
	PurposeMemorySeal    Purpose = "memory-seal"
	PurposeLinkSeal      Purpose = "link-seal"
	PurposeHeldSeal      Purpose = "held-seal"
)

// The store's refusals. ErrNotAnnounced is the cryptojob sentinel, so either name matches.
var (
	ErrKeyExists    = errors.New("a key with this id is already in the key store")
	ErrNotAnnounced = cryptojob.ErrNotAnnounced
)

// Entry is a key's public record: never the private or secret material.
type Entry struct {
	ID         cryptojob.KeyID
	Algorithm  string
	Purpose    Purpose
	Generation string
	ValidFrom  time.Time
	AnnounceAt *time.Time
	ValidTo    *time.Time
	Public     []byte
}

// Key is an entry with its material, which only Signer and Secret read. Printing it shows only id and algorithm.
type Key struct {
	Entry
	material []byte
}

func (k Key) String() string             { return fmt.Sprintf("key %s (%s)", k.ID, k.Algorithm) }
func (k Key) GoString() string           { return k.String() }
func (k Key) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(k.String())) }

func (k Key) announced(now time.Time) bool { return k.AnnounceAt != nil && !now.Before(*k.AnnounceAt) }

func (k Key) refuse(job suite.Job, reason string) error {
	return &cryptojob.Refusal{Job: job, KeyID: k.ID, Reason: reason, Err: ErrNotAnnounced}
}

// Signer gives the signing key, refusing with ErrNotAnnounced before its announce time.
func (k Key) Signer(now time.Time) (cryptojob.PrivateKey, error) {
	if !k.announced(now) {
		return nil, k.refuse(suite.JobSignLongLived, "it is not announced yet; wait for its announce time")
	}
	return cryptojob.ParsePrivate(k.Algorithm, k.material, k.Generation)
}

// Secret gives the secret key. Before the announce time it is refused for sealing but given for opening.
func (k Key) Secret(now time.Time, forOpen bool) (cryptojob.SecretKey, error) {
	if !forOpen && !k.announced(now) {
		return nil, k.refuse(suite.JobSeal, "it is not announced yet; wait for its announce time")
	}
	return cryptojob.NewSecretKey(k.ID, k.Algorithm, k.material)
}

// Store is the add-only key store. No Delete, Replace or Put exists.
type Store interface {
	// Add stores a new key; ErrKeyExists on a known id.
	Add(ctx context.Context, e Entry, material []byte) error
	Announce(ctx context.Context, id cryptojob.KeyID, at time.Time) error
	Get(ctx context.Context, id cryptojob.KeyID) (Key, error)
	List(ctx context.Context, p Purpose) ([]Entry, error)
	// Current gives the newest announced, unretired generation: one Key per algorithm.
	Current(ctx context.Context, p Purpose, now time.Time) ([]Key, error)
	// MarkRetired writes ValidTo only.
	MarkRetired(ctx context.Context, id cryptojob.KeyID, at time.Time) error
}

// Backend stores a key's record once and appends markers (announce, retire) after it; it never rewrites either.
type Backend interface {
	Create(ctx context.Context, id cryptojob.KeyID, record []byte) error
	Append(ctx context.Context, id cryptojob.KeyID, marker []byte) error
	Read(ctx context.Context, id cryptojob.KeyID) (record []byte, markers [][]byte, err error)
	IDs(ctx context.Context) ([]cryptojob.KeyID, error)
}

// The implementation sets these from its init function.
//
//nolint:gochecknoglobals // the seam's two hooks
var (
	openStore = func(Backend) Store { return notBuiltStore{} }
	ringOf    = func(Store, Purpose) cryptojob.KeyRing { return notBuiltRing{} }
)

// Open builds the store over a backend, with the announce gate and current-key selection.
func Open(b Backend) Store { return openStore(b) }

// Ring gives the sealing job the keys of one purpose.
func Ring(s Store, p Purpose) cryptojob.KeyRing { return ringOf(s, p) }

var errNotBuilt = &cryptojob.Refusal{
	Job:    suite.JobSeal,
	Reason: "the key store is not built yet; use a build with the key store",
	Err:    cryptojob.ErrNotBuilt,
}

type notBuiltStore struct{}

func (notBuiltStore) Add(context.Context, Entry, []byte) error { return errNotBuilt }

func (notBuiltStore) Announce(context.Context, cryptojob.KeyID, time.Time) error { return errNotBuilt }

func (notBuiltStore) Get(context.Context, cryptojob.KeyID) (Key, error) { return Key{}, errNotBuilt }

func (notBuiltStore) List(context.Context, Purpose) ([]Entry, error) { return nil, errNotBuilt }

func (notBuiltStore) Current(context.Context, Purpose, time.Time) ([]Key, error) {
	return nil, errNotBuilt
}

func (notBuiltStore) MarkRetired(context.Context, cryptojob.KeyID, time.Time) error {
	return errNotBuilt
}

type notBuiltRing struct{}

func (notBuiltRing) Current(time.Time) (cryptojob.SecretKey, error) { return nil, errNotBuilt }

func (notBuiltRing) ByID(cryptojob.KeyID) (cryptojob.SecretKey, error) { return nil, errNotBuilt }
func (notBuiltRing) Legacy() []cryptojob.SecretKey                     { return nil }
