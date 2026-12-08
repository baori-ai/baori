package keystore

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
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

func earliest(held *time.Time, at time.Time) *time.Time {
	if held == nil || at.Before(*held) {
		return &at
	}
	return held
}
