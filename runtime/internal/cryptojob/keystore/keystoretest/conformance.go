// Package keystoretest is the conformance suite every key store backend passes (FR-45, AC-32): a record is created
// once and never overwritten, markers are only appended, an unknown id reads as not found, and the store built over
// the backend keeps its add-only, announce-gated behaviour. No error it sees may hold key material (AC-34).
package keystoretest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	harness "github.com/baori-ai/baori/runtime/internal/suite"
)

const (
	gcm   = "aes-256-gcm"
	oldID = "s1:conformance-old"
)

// Run runs the suite against fresh backends from newBackend.
func Run(t *testing.T, newBackend func(t *testing.T) keystore.Backend) {
	t.Helper()
	RunOn(harness.Of(t), func(t harness.T) keystore.Backend { return newBackend(t.Testing()) })
}

// RunOn runs the suite and reports to t, a real test or a recorder, so a test can run it on a backend that breaks the
// contract and read which checks name it.
func RunOn(t harness.T, newBackend func(t harness.T) keystore.Backend) {
	t.Helper()
	t.Run("a record is created once and never overwritten", func(t harness.T) { createOnce(t, newBackend(t)) })
	t.Run("markers are appended in order", func(t harness.T) { appendOnly(t, newBackend(t)) })
	t.Run("an unknown id is not found", func(t harness.T) { unknown(t, newBackend(t)) })
	t.Run("the store refuses a known id and keeps the key", func(t harness.T) { storeAddOnly(t, newBackend(t)) })
	t.Run("a key is used only after its announce time", func(t harness.T) { announceGate(t, newBackend(t)) })
	t.Run("a retired signing key stays listed and verifies", func(t harness.T) { retired(t, newBackend(t)) })
}

// must fails the check at once when err is set.
func must(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}

// Material is 32 fresh random bytes.
func Material(tb testing.TB) []byte {
	tb.Helper()
	b := make([]byte, 32)
	_, err := rand.Read(b)
	must(tb, err)
	return b
}

// NoMaterial fails when an error's text holds material as raw bytes, hex or base64 (AC-34).
func NoMaterial(tb testing.TB, err error, material []byte) {
	tb.Helper()
	if err == nil || len(material) == 0 {
		return
	}
	text := err.Error()
	for _, form := range []string{
		string(material), hex.EncodeToString(material), strings.ToUpper(hex.EncodeToString(material)),
		base64.StdEncoding.EncodeToString(material), base64.RawURLEncoding.EncodeToString(material),
	} {
		if strings.Contains(text, form) {
			tb.Fatalf("AC-34 an error holds key material: %q", text)
		}
	}
}

func createOnce(t harness.T, b keystore.Backend) {
	t.Helper()
	ctx := context.Background()
	first, second := []byte(`{"first":true}`), []byte(`{"second":true}`)
	if err := b.Create(ctx, "s1:conformance-a", first); err != nil {
		t.Fatalf("AC-32 create: %v", err)
	}
	for _, record := range [][]byte{second, first} {
		err := b.Create(ctx, "s1:conformance-a", record)
		if !errors.Is(err, fs.ErrExist) {
			t.Fatalf("AC-29 AC-32 a second create of a known id is %v, want fs.ErrExist", err)
		}
		NoMaterial(t, err, record)
	}
	got, markers, err := b.Read(ctx, "s1:conformance-a")
	if err != nil || !bytes.Equal(got, first) || len(markers) != 0 {
		t.Fatalf("AC-29 AC-32 the record was overwritten or lost: %q %d %v", got, len(markers), err)
	}
	if err := b.Create(ctx, "k1:conformance-b", second); err != nil {
		t.Fatalf("AC-32 create a second key: %v", err)
	}
	ids, err := b.IDs(ctx)
	if err != nil || !slices.Equal(ids, []cryptojob.KeyID{"k1:conformance-b", "s1:conformance-a"}) {
		t.Fatalf("AC-32 the ids are %v, %v", ids, err)
	}
}

func appendOnly(t harness.T, b keystore.Backend) {
	t.Helper()
	ctx := context.Background()
	must(t, b.Create(ctx, "s1:conformance-m", []byte("record")))
	for _, m := range []string{`{"kind":"announce"}`, `{"kind":"retire"}`} {
		if err := b.Append(ctx, "s1:conformance-m", []byte(m)); err != nil {
			t.Fatalf("AC-32 append: %v", err)
		}
	}
	record, markers, err := b.Read(ctx, "s1:conformance-m")
	if err != nil || string(record) != "record" || len(markers) != 2 {
		t.Fatalf("AC-32 read after append: %q %q %v", record, markers, err)
	}
	got := []string{string(markers[0]), string(markers[1])}
	slices.Sort(got)
	if !slices.Equal(got, []string{`{"kind":"announce"}`, `{"kind":"retire"}`}) {
		t.Fatalf("AC-32 the markers are %q", got)
	}
}

func unknown(t harness.T, b keystore.Backend) {
	t.Helper()
	ctx := context.Background()
	if _, _, err := b.Read(ctx, "s1:conformance-none"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("AC-32 reading an unknown id: %v", err)
	}
	if err := b.Append(ctx, "s1:conformance-none", []byte("{}")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("AC-32 appending to an unknown id: %v", err)
	}
	if _, _, err := b.Read(ctx, "s1:conformance-none"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("AC-32 an append to an unknown id made it: %v", err)
	}
	ids, err := b.IDs(ctx)
	if err != nil || len(ids) != 0 {
		t.Fatalf("AC-32 an empty backend lists %v, %v", ids, err)
	}
}

func storeAddOnly(t harness.T, b keystore.Backend) {
	t.Helper()
	ctx := context.Background()
	s := keystore.Open(b)
	first, other := Material(t), Material(t)
	at := time.Now().Add(-time.Hour).UTC()
	e := keystore.Entry{
		ID: "s1:conformance-seal", Algorithm: gcm, Purpose: keystore.PurposeMemorySeal, Generation: "g1",
		ValidFrom: at, AnnounceAt: &at,
	}
	if err := s.Add(ctx, e, first); err != nil {
		t.Fatalf("AC-32 add: %v", err)
	}
	err := s.Add(ctx, e, other)
	if !errors.Is(err, keystore.ErrKeyExists) {
		t.Fatalf("AC-29 a second add of a known id is %v, want ErrKeyExists", err)
	}
	NoMaterial(t, err, other)
	NoMaterial(t, err, first)
	k, err := s.Get(ctx, e.ID)
	if err != nil || !keystore.Holds(k, first) || keystore.Holds(k, other) {
		t.Fatalf("AC-29 the key changed after a refused add: %v", err)
	}
	long := keystore.Entry{
		ID: cryptojob.KeyID("s1:" + strings.Repeat("a", 40)), Algorithm: gcm,
		Purpose: keystore.PurposeMemorySeal,
	}
	if err := s.Add(ctx, long, first); err == nil {
		t.Fatal("AC-29 a secret key id longer than 32 bytes was added (EC-11)")
	}
	if _, err := s.Get(ctx, "s1:conformance-none"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("AC-32 an unknown key: %v", err)
	}
}

//nolint:gocyclo,funlen // one scenario, read top to bottom
func announceGate(t harness.T, b keystore.Backend) {
	t.Helper()
	ctx := context.Background()
	s := keystore.Open(b)
	now := time.Now().UTC()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	oldKey, newKey := Material(t), Material(t)
	add := func(id cryptojob.KeyID, gen string, announce *time.Time, material []byte) {
		e := keystore.Entry{
			ID: id, Algorithm: gcm, Purpose: keystore.PurposeLinkSeal, Generation: gen,
			ValidFrom: past, AnnounceAt: announce,
		}
		must(t, s.Add(ctx, e, material))
	}
	add(oldID, "g1", &past, oldKey)
	add("s1:conformance-new", "g2", nil, newKey)
	if err := s.Announce(ctx, "s1:conformance-new", future); err != nil {
		t.Fatalf("AC-30 announce: %v", err)
	}
	if err := s.Announce(ctx, "s1:conformance-new", now); err == nil {
		t.Fatal("AC-30 a second announce moved the announce time")
	}
	current, err := s.Current(ctx, keystore.PurposeLinkSeal, now)
	if err != nil || len(current) != 1 || current[0].ID != oldID {
		t.Fatalf("AC-30 before the announce time the current key is %v, %v", current, err)
	}
	k, err := s.Get(ctx, "s1:conformance-new")
	must(t, err)
	if _, err := k.Secret(now, false); !errors.Is(err, keystore.ErrNotAnnounced) {
		t.Fatalf("AC-30 sealing with a key before its announce time: %v", err)
	}
	if _, err := k.Secret(now, true); err != nil {
		t.Fatalf("AC-30 opening with a key before its announce time: %v", err)
	}
	ring := keystore.Ring(s, keystore.PurposeLinkSeal)
	if held, err := ring.Current(now); err != nil || held.ID() != oldID {
		t.Fatalf("AC-30 the ring's current key before the announce time is %v, %v", held, err)
	}
	sealed, err := cryptojob.Seal(ring, now, []byte("value"), []byte("context"))
	if err != nil {
		t.Fatalf("AC-30 seal: %v", err)
	}
	if opened, info, err := cryptojob.Open(ring, now, sealed, []byte("context")); err != nil ||
		string(opened) != "value" || info.KeyID != oldID {
		t.Fatalf("AC-30 the value was not sealed under the current key: %v %v", info, err)
	}
	later := future.Add(time.Minute)
	if held, err := ring.Current(later); err != nil || held.ID() != "s1:conformance-new" {
		t.Fatalf("AC-30 after the announce time the current key is %v, %v", held, err)
	}
	if opened, _, err := cryptojob.Open(ring, later, sealed, []byte("context")); err != nil || string(opened) != "value" {
		t.Fatalf("AC-30 a value under the earlier key no longer opens: %v", err)
	}
}

//nolint:gocyclo,funlen // one scenario, read top to bottom
func retired(t harness.T, b keystore.Backend) {
	t.Helper()
	ctx := context.Background()
	s := keystore.Open(b)
	now := time.Now().UTC()
	signer, private, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, "g1", rand.Reader)
	must(t, err)
	from := now.Add(-48 * time.Hour)
	e := keystore.Entry{
		ID: signer.ID(), Algorithm: signer.Algorithm(), Purpose: keystore.PurposeServerSigning,
		Generation: "g1", ValidFrom: from,
	}
	if err := s.Add(ctx, e, private); err != nil {
		t.Fatalf("AC-31 add a signing key: %v", err)
	}
	k, err := s.Get(ctx, signer.ID())
	must(t, err)
	if _, err := k.Signer(now); !errors.Is(err, keystore.ErrNotAnnounced) {
		t.Fatalf("AC-30 signing before the announce time: %v", err)
	}
	NoMaterial(t, err, private)
	must(t, s.Announce(ctx, signer.ID(), from))
	if k, err = s.Get(ctx, signer.ID()); err != nil {
		t.Fatal(err)
	}
	held, err := k.Signer(now)
	if err != nil {
		t.Fatalf("AC-30 signing after the announce time: %v", err)
	}
	signature, err := cryptojob.Sign(suite.JobSignLongLived, held, []byte("statement"))
	must(t, err)
	to := now.Add(-time.Hour)
	if err := s.MarkRetired(ctx, signer.ID(), to); err != nil {
		t.Fatalf("AC-31 retire: %v", err)
	}
	if err := s.MarkRetired(ctx, signer.ID(), now); err == nil {
		t.Fatal("AC-31 a second retire moved the valid-to time")
	}
	if _, err := s.Current(ctx, keystore.PurposeServerSigning, now); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("AC-31 a retired key is still current: %v", err)
	}
	listed, err := s.List(ctx, keystore.PurposeServerSigning)
	if err != nil || len(listed) != 1 {
		t.Fatalf("AC-31 the retired key is not listed: %v %v", listed, err)
	}
	entry := listed[0]
	if !entry.ValidFrom.Equal(from) || entry.ValidTo == nil || !entry.ValidTo.Equal(to) || entry.AnnounceAt == nil {
		t.Fatalf("AC-31 the retired key lists valid-from %v and valid-to %v", entry.ValidFrom, entry.ValidTo)
	}
	public, err := cryptojob.ParsePublic(entry.Algorithm, entry.Public, entry.Generation)
	if err != nil || public.ID != signer.ID() {
		t.Fatalf("AC-31 the listed public key: %v", err)
	}
	if err := cryptojob.Verify(suite.JobSignLongLived, public, []byte("statement"), signature); err != nil {
		t.Fatalf("AC-31 an old signature under the retired key no longer verifies: %v", err)
	}
}
