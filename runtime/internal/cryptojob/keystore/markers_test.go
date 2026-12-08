package keystore

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// partial is a memory backend whose appends, or reads of one id, fail.
type partial struct {
	Backend
	appendErr error
	badID     cryptojob.KeyID
}

func (p *partial) Append(ctx context.Context, id cryptojob.KeyID, m []byte) error {
	if p.appendErr != nil {
		return p.appendErr
	}
	return p.Backend.Append(ctx, id, m)
}

func (p *partial) Read(ctx context.Context, id cryptojob.KeyID) ([]byte, [][]byte, error) {
	if id == p.badID {
		return nil, nil, errBroken
	}
	return p.Backend.Read(ctx, id)
}

// @obligation AC-31
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC31MarkersSettleOnTheEarliestAndAreNeverMoved(t *testing.T) {
	ctx := context.Background()
	b := &partial{Backend: Memory()}
	s := Open(b)
	now := time.Now().UTC()
	add(t, s, "s1:m", gcm, "g1", PurposeLinkSeal, nil)
	for _, at := range []time.Time{now, now.Add(-time.Hour), now.Add(time.Hour)} {
		body, _ := json.Marshal(marker{Kind: markRetire, At: at})
		if err := b.Append(ctx, "s1:m", body); err != nil {
			t.Fatal(err)
		}
	}
	k, err := s.Get(ctx, "s1:m")
	if err != nil || k.ValidTo == nil || !k.ValidTo.Equal(now.Add(-time.Hour)) {
		t.Fatalf("AC-31 two replicas' retire markers settle on %v, %v", k.ValidTo, err)
	}
	if err := s.Announce(ctx, "s1:m", now); err == nil {
		t.Fatal("AC-31 a retired key was announced")
	}
	add(t, s, "s1:n", gcm, "g1", PurposeHeldSeal, nil)
	b.appendErr = errBroken
	if err := s.Announce(ctx, "s1:n", now); !errors.Is(err, errBroken) {
		t.Fatalf("AC-31 a failed marker write: %v", err)
	}
	b.appendErr, b.badID = nil, "s1:n"
	if _, err := s.List(ctx, PurposeHeldSeal); !errors.Is(err, errBroken) {
		t.Fatalf("AC-31 a key that cannot be read stops the list: %v", err)
	}
	if _, err := Ring(s, PurposeHeldSeal).ByID("s1:n"); !errors.Is(err, errBroken) {
		t.Fatalf("AC-31 the ring hid a read failure: %v", err)
	}
	_ = b.Append(ctx, "s1:m", []byte("not json"))
	if _, err := s.Get(ctx, "s1:m"); !errors.Is(err, errBadRecord) {
		t.Fatalf("AC-31 a damaged marker: %v", err)
	}
	if envRank("s1:env-other") <= envRank("s1:env-older-8") {
		t.Fatal("AC-33 an unknown environment label sorts before the known ones")
	}
}

// @obligation AC-34
func TestAC34ABackendFailureOnAddNamesTheIDOnly(t *testing.T) {
	held := material(t)
	err := Open(&broken{}).Add(context.Background(),
		Entry{ID: idX, Algorithm: gcm, Purpose: PurposeMemorySeal}, held)
	if !errors.Is(err, errBroken) || errors.Is(err, ErrKeyExists) || !strings.Contains(err.Error(), idX) {
		t.Fatalf("AC-34 a failed add: %v", err)
	}
	noMaterial(t, err, held)
}

// @obligation AC-29
// @obligation AC-30
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestAC29AC30TheMemoryStoreKeepsASigningKeyOnceAndGatesIt(t *testing.T) {
	ctx := context.Background()
	b := Memory()
	s := Open(b)
	signer, private, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgECDSAP256, "g1", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	e := Entry{ID: signer.ID(), Algorithm: signer.Algorithm(), Purpose: PurposeServerSigning, Generation: "g1"}
	if err := s.Add(ctx, e, private); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(ctx, e, private); !errors.Is(err, ErrKeyExists) {
		t.Fatalf("AC-29 a second add: %v", err)
	}
	if err := b.Append(ctx, "k1:none", []byte("{}")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("AC-29 an append to an unknown id: %v", err)
	}
	k, err := s.Get(ctx, signer.ID())
	if err != nil || !Holds(k, private) || Holds(Key{}, private) || k.ValidFrom.IsZero() {
		t.Fatalf("AC-29 the stored key: %v", err)
	}
	if _, err := k.Signer(time.Now()); !errors.Is(err, ErrNotAnnounced) {
		t.Fatalf("AC-30 signing before the announce time: %v", err)
	}
	if err := s.Announce(ctx, signer.ID(), time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.Announce(ctx, signer.ID(), time.Now()); !errors.Is(err, errMarked) {
		t.Fatalf("AC-30 a second announce: %v", err)
	}
	if k, err = s.Get(ctx, signer.ID()); err != nil {
		t.Fatal(err)
	}
	if held, err := k.Signer(time.Now()); err != nil || held.ID() != signer.ID() {
		t.Fatalf("AC-30 signing after the announce time: %v", err)
	}
	if err := s.MarkRetired(ctx, signer.ID(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkRetired(ctx, signer.ID(), time.Now()); !errors.Is(err, errMarked) {
		t.Fatalf("AC-31 a second retire: %v", err)
	}
	wrong := e
	wrong.ID = "k1:other"
	if err := s.Add(ctx, wrong, private); !errors.Is(err, errBadEntry) {
		t.Fatalf("AC-29 a signing key under another id: %v", err)
	}
	if err := s.Add(ctx, Entry{ID: "s1:p", Algorithm: "a", Purpose: "unknown"}, private); !errors.Is(err, errBadEntry) {
		t.Fatalf("AC-29 an unknown purpose: %v", err)
	}
	if _, err := s.Get(ctx, "s1:none"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("AC-29 an unknown key: %v", err)
	}
	if err := b.Create(ctx, "s1:bad", []byte("{")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "s1:bad"); !errors.Is(err, errBadRecord) {
		t.Fatalf("AC-29 a damaged record: %v", err)
	}
}
