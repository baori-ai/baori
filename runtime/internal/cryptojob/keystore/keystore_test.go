package keystore

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/awssm"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/filestore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// @obligation AC-29
func TestAC29TheStoreHasOnlyTheSixAddOnlyMethods(t *testing.T) {
	store := reflect.TypeFor[Store]()
	names := []string{}
	for i := range store.NumMethod() {
		names = append(names, store.Method(i).Name)
	}
	if !slices.Equal(names, []string{"Add", "Announce", "Current", "Get", "List", "MarkRetired"}) {
		t.Fatalf("AC-29 the store's methods are %v", names)
	}
	backend := reflect.TypeFor[Backend]()
	names = names[:0]
	for i := range backend.NumMethod() {
		names = append(names, backend.Method(i).Name)
	}
	if !slices.Equal(names, []string{"Append", "Create", "IDs", "Read"}) {
		t.Fatalf("AC-29 the backend's methods are %v", names)
	}
	opened := reflect.TypeOf(Open(Memory()))
	for _, banned := range []string{"Delete", "Replace", "Put", "Remove", "Update"} {
		if _, found := opened.MethodByName(banned); found {
			t.Fatalf("AC-29 the store has a %s method", banned)
		}
	}
}

func add(t *testing.T, s Store, id cryptojob.KeyID, alg, gen string, p Purpose,
	announce *time.Time,
) []byte {
	t.Helper()
	material := material(t)
	err := s.Add(context.Background(), Entry{
		ID: id, Algorithm: alg, Purpose: p, Generation: gen, ValidFrom: time.Now().UTC(), AnnounceAt: announce,
	}, material)
	if err != nil {
		t.Fatal(err)
	}
	return material
}

// @obligation AC-30
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC30CurrentIsTheNewestAnnouncedGenerationOnePerAlgorithm(t *testing.T) {
	ctx := context.Background()
	s := Open(Memory())
	now := time.Now().UTC()
	early, late, future := now.Add(-2*time.Hour), now.Add(-time.Hour), now.Add(time.Hour)
	add(t, s, "s1:g1-gcm", gcm, "g1", PurposeHeldSeal, &early)
	add(t, s, "s1:g2-gcm", gcm, "g2", PurposeHeldSeal, &late)
	add(t, s, "s1:g2-other", "other-cipher", "g2", PurposeHeldSeal, &late)
	add(t, s, "s1:g3-gcm", gcm, "g3", PurposeHeldSeal, &future)
	add(t, s, "s1:other-purpose", gcm, "g9", PurposeLinkSeal, &now)
	current, err := s.Current(ctx, PurposeHeldSeal, now)
	if err != nil || len(current) != 2 || current[0].ID != "s1:g2-gcm" || current[1].ID != "s1:g2-other" {
		t.Fatalf("AC-30 the current keys are %v, %v", current, err)
	}
	if err := s.MarkRetired(ctx, "s1:g2-gcm", now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	current, err = s.Current(ctx, PurposeHeldSeal, now)
	if err != nil || len(current) != 1 || current[0].ID != "s1:g2-other" {
		t.Fatalf("AC-30 after retiring one the current keys are %v, %v", current, err)
	}
	ring := Ring(s, PurposeHeldSeal)
	if k, err := ring.Current(now.Add(2 * time.Hour)); err != nil || k.ID() != "s1:g3-gcm" {
		t.Fatalf("AC-30 the ring after the announce time gives %v, %v", k, err)
	}
	if _, err := ring.ByID("s1:other-purpose"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("AC-30 the ring gave a key of another purpose: %v", err)
	}
	if _, err := Ring(s, PurposeServerSigning).Current(now); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("AC-30 an empty purpose has a current key: %v", err)
	}
}

// @obligation AC-29
func TestAC29TheStoreRefusesBadEntries(t *testing.T) {
	ctx := context.Background()
	s := Open(Memory())
	material := material(t)
	now := time.Now()
	for name, e := range map[string]Entry{
		"no id":         {Algorithm: gcm, Purpose: PurposeMemorySeal},
		"no purpose":    {ID: idX, Algorithm: gcm},
		"retired":       {ID: idX, Algorithm: gcm, Purpose: PurposeMemorySeal, ValidTo: &now},
		"bad signing":   {ID: "k1:x", Algorithm: cryptojob.AlgMLDSA65, Purpose: PurposeServerSigning},
		"wrong signing": {ID: "k1:x", Algorithm: cryptojob.AlgECDSAP256, Purpose: PurposeServerSigning},
	} {
		err := s.Add(ctx, e, material)
		if err == nil {
			t.Fatalf("AC-29 %s was added", name)
		}
		noMaterial(t, err, material)
	}
	if err := s.Add(ctx, Entry{ID: idX, Algorithm: "a", Purpose: PurposeLinkSeal}, nil); err == nil {
		t.Fatal("AC-29 a key with no material was added")
	}
	if err := s.Announce(ctx, "s1:none", now); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("AC-29 announcing an unknown key: %v", err)
	}
	if err := s.MarkRetired(ctx, "s1:none", now); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("AC-29 retiring an unknown key: %v", err)
	}
}

// broken is a backend whose every call fails, and whose stored bytes can be damaged.
type broken struct {
	Backend
	fail   bool
	record []byte
	marker []byte
}

var errBroken = errors.New("the backend is down")

func (b *broken) Create(context.Context, cryptojob.KeyID, []byte) error { return errBroken }
func (b *broken) Append(context.Context, cryptojob.KeyID, []byte) error { return errBroken }
func (b *broken) IDs(context.Context) ([]cryptojob.KeyID, error) {
	if b.fail {
		return nil, errBroken
	}
	return []cryptojob.KeyID{idX}, nil
}

func (b *broken) Read(context.Context, cryptojob.KeyID) ([]byte, [][]byte, error) {
	if b.fail {
		return nil, nil, errBroken
	}
	return b.record, [][]byte{b.marker}, nil
}

// @obligation AC-34
func TestAC34NoStoreFailureOrPrintHoldsKeyMaterial(t *testing.T) {
	ctx := context.Background()
	material := material(t)
	var logged bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logged, nil))
	down := Open(&broken{fail: true})
	errs := []error{
		down.Add(ctx, Entry{ID: idX, Algorithm: gcm, Purpose: PurposeMemorySeal}, material),
		down.Announce(ctx, idX, time.Now()), down.MarkRetired(ctx, idX, time.Now()),
	}
	_, err := down.List(ctx, PurposeMemorySeal)
	errs = append(errs, err)
	_, err = down.Current(ctx, PurposeMemorySeal, time.Now())
	errs = append(errs, err)
	damaged := Open(&broken{record: []byte(`{"id":idX,"material":"` + string(material) + `"`)})
	_, err = damaged.Get(ctx, idX)
	errs = append(errs, err)
	for _, err := range errs {
		if err == nil {
			t.Fatal("AC-34 a failing backend gave no error")
		}
		noMaterial(t, err, material)
		log.Error("key store", "error", err)
	}
	s := Open(Memory())
	held := add(t, s, "s1:printed", gcm, "g1", PurposeMemorySeal, nil)
	k, err := s.Get(ctx, "s1:printed")
	if err != nil {
		t.Fatal(err)
	}
	_, refused := k.Secret(time.Now(), false)
	noMaterial(t, refused, held)
	log.Info("key", "key", k, "refused", refused)
	printed := fmt.Errorf("%v %+v %#v %s %q", k, k, k, k, k)
	noMaterial(t, printed, held)
	noMaterial(t, errors.New(logged.String()), held)
	noMaterial(t, errors.New(logged.String()), material)
}

// @obligation AC-33
func TestAC33TheRingTriesTheEnvironmentKeysInImportOrder(t *testing.T) {
	s := Open(Memory())
	for _, id := range []cryptojob.KeyID{
		"s1:env-older-10", "s1:env-older-2", "s1:env-previous", "s1:env-live",
		"s1:env-older-1", "s1:not-env",
	} {
		add(t, s, id, gcm, string(id), PurposeMemorySeal, nil)
	}
	got := []cryptojob.KeyID{}
	for _, k := range Ring(s, PurposeMemorySeal).Legacy() {
		got = append(got, k.ID())
	}
	want := []cryptojob.KeyID{"s1:env-live", "s1:env-previous", "s1:env-older-1", "s1:env-older-2", "s1:env-older-10"}
	if !slices.Equal(got, want) {
		t.Fatalf("AC-33 the legacy keys are %v", got)
	}
	if Ring(Open(&broken{fail: true}), PurposeMemorySeal).Legacy() != nil {
		t.Fatal("AC-33 a failing store gave legacy keys")
	}
}

// @obligation AC-32
func TestAC32EachHostHasItsBackend(t *testing.T) {
	dir := t.TempDir()
	for _, host := range []string{HostDocker, HostSelfHosted, HostLocal} {
		b, err := ForHost(host, HostConfig{Dir: dir})
		if _, ok := b.(*filestore.Folder); err != nil || !ok {
			t.Fatalf("AC-32 %s gives %T, %v", host, b, err)
		}
	}
	b, err := ForHost(HostAWS, HostConfig{AWS: &call.Client{}})
	if _, ok := b.(*awssm.Secrets); err != nil || !ok {
		t.Fatalf("AC-32 aws gives %T, %v", b, err)
	}
	for name, cfg := range map[string]HostConfig{
		HostAWS:     {},
		HostDocker:  {},
		"elsewhere": {Dir: dir},
	} {
		if b, err := ForHost(name, cfg); err == nil || b != nil {
			t.Fatalf("AC-32 %s with %+v gives %T, %v", name, cfg, b, err)
		}
	}
	if _, err := ForHost("elsewhere", HostConfig{}); !errors.Is(err, ErrHost) {
		t.Fatalf("AC-32 an unknown host: %v", err)
	}
}

const (
	gcm = "aes-256-gcm"
	idX = "s1:x"
)

func material(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

// noMaterial is keystoretest.NoMaterial, which this package's own tests cannot import.
func noMaterial(t *testing.T, err error, held []byte) {
	t.Helper()
	if err == nil {
		return
	}
	for _, form := range []string{string(held), hex.EncodeToString(held), base64.StdEncoding.EncodeToString(held)} {
		if strings.Contains(err.Error(), form) {
			t.Fatalf("AC-34 an error holds key material: %q", err)
		}
	}
}

// @obligation AC-29
func TestAC29TheSeamAnswersNotBuiltUntilTheStoreIsSet(t *testing.T) {
	ctx := context.Background()
	var s notBuiltStore
	var r notBuiltRing
	now := time.Now()
	_, getErr := s.Get(ctx, idX)
	_, listErr := s.List(ctx, PurposeMemorySeal)
	_, currentErr := s.Current(ctx, PurposeMemorySeal, now)
	_, ringErr := r.Current(now)
	_, byIDErr := r.ByID(idX)
	for _, err := range []error{
		s.Add(ctx, Entry{}, nil), s.Announce(ctx, idX, now), getErr, listErr, currentErr,
		s.MarkRetired(ctx, idX, now), ringErr, byIDErr,
	} {
		if !errors.Is(err, cryptojob.ErrNotBuilt) {
			t.Fatalf("AC-29 the stub answered %v", err)
		}
	}
	if r.Legacy() != nil {
		t.Fatal("AC-29 the stub ring has legacy keys")
	}
	if _, ok := Open(Memory()).(*store); !ok {
		t.Fatal("AC-29 Open does not give the add-only store")
	}
	if got := (Key{Entry: Entry{ID: idX, Algorithm: gcm}}).GoString(); got != "key s1:x (aes-256-gcm)" {
		t.Fatalf("AC-34 a key prints as %q", got)
	}
}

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
