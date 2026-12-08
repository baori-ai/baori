package rotation_test

// @obligation AC-44 AC-45

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

const day = 24 * time.Hour

// start is day 0 of every schedule test.
func start() time.Time { return time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC) }

// clock is an injected clock a test moves.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) at(days int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = start().Add(time.Duration(days) * day)
}

func loaded(t *testing.T) *suite.Suite {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

// seeded is a key store holding, from day 0 and announced then, one server-signing generation and one memory key.
type seeded struct {
	store    keystore.Store
	memoryID cryptojob.KeyID
	material map[cryptojob.KeyID][]byte
}

func seed(t *testing.T) *seeded {
	t.Helper()
	ctx, s := context.Background(), loaded(t)
	store := keystore.Open(keystore.Memory())
	from := start()
	for _, alg := range s.Signing.LongLived {
		k, material, err := cryptojob.NewSigningKey(suite.JobSignLongLived, alg, "g0", rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Add(ctx, keystore.Entry{
			ID: k.ID(), Algorithm: alg, Purpose: keystore.PurposeServerSigning, Generation: "g0", ValidFrom: from,
			AnnounceAt: &from,
		}, material); err != nil {
			t.Fatal(err)
		}
	}
	out := &seeded{store: store, memoryID: "s1:day-zero", material: map[cryptojob.KeyID][]byte{}}
	out.material[out.memoryID] = randomBytes(t, 32)
	if err := store.Add(ctx, keystore.Entry{
		ID: out.memoryID, Algorithm: s.Sealing.Cipher, Purpose: keystore.PurposeMemorySeal,
		Generation: string(out.memoryID), ValidFrom: from, AnnounceAt: &from,
	}, out.material[out.memoryID]); err != nil {
		t.Fatal(err)
	}
	return out
}

func scheduleOn(t *testing.T, store keystore.Store, c *clock, log *slog.Logger) *rotation.Schedule {
	t.Helper()
	return &rotation.Schedule{Store: store, Suite: loaded(t), Now: c.Now, AnnounceLead: 2 * day, Log: log}
}

func tickAt(t *testing.T, s *rotation.Schedule, c *clock, days int) []rotation.Added {
	t.Helper()
	c.at(days)
	added, err := s.Tick(context.Background())
	if err != nil {
		t.Fatalf("day %d: %v", days, err)
	}
	return added
}

func ofPurpose(added []rotation.Added, p keystore.Purpose) []rotation.Added {
	var out []rotation.Added
	for _, a := range added {
		if a.Purpose == p {
			out = append(out, a)
		}
	}
	return out
}

func currentIDs(t *testing.T, store keystore.Store, p keystore.Purpose, at time.Time) []cryptojob.KeyID {
	t.Helper()
	keys, err := store.Current(context.Background(), p, at)
	if err != nil {
		t.Fatal(err)
	}
	var ids []cryptojob.KeyID
	for _, k := range keys {
		ids = append(ids, k.ID)
	}
	return ids
}

func TestAC44TheSuitePeriodsAreNinetyAndThreeHundredSixtyFiveDays(t *testing.T) {
	s := loaded(t)
	if s.Rotation.ServerKey != 90*day || s.Rotation.MemoryKey != 365*day {
		t.Fatalf("rotation periods %v and %v, want 90 and 365 days", s.Rotation.ServerKey, s.Rotation.MemoryKey)
	}
}

func TestAC44NoKeyAtDay89ANewServerKeyAtDay90AnnouncedBeforeUseAndAMemoryKeyAtDay365(t *testing.T) {
	seeded := seed(t)
	store, c := seeded.store, &clock{}
	s := scheduleOn(t, store, c, nil)
	before := currentIDs(t, store, keystore.PurposeServerSigning, start())
	for _, days := range []int{0, 1, 45, 89} {
		if added := tickAt(t, s, c, days); len(added) != 0 {
			t.Fatalf("day %d added %+v", days, added)
		}
	}
	added := tickAt(t, s, c, 90)
	server := ofPurpose(added, keystore.PurposeServerSigning)
	if len(server) != len(loaded(t).Signing.LongLived) || len(ofPurpose(added, keystore.PurposeMemorySeal)) != 0 {
		t.Fatalf("day 90 added %+v, want one server generation of every long-lived algorithm and no memory key", added)
	}
	usedOnlyAfterItsAnnounceTime(t, store, server[0], c.Now(), before)
	for _, days := range []int{91, 179, 300, 364} {
		if memoryKeys := ofPurpose(tickAt(t, s, c, days), keystore.PurposeMemorySeal); len(memoryKeys) != 0 {
			t.Fatalf("day %d added a memory key", days)
		}
	}
	memoryKeys := ofPurpose(tickAt(t, s, c, 365), keystore.PurposeMemorySeal)
	if len(memoryKeys) != 1 || memoryKeys[0].Algorithm != loaded(t).Sealing.Cipher ||
		!memoryKeys[0].AnnounceAt.After(c.Now()) {
		t.Fatalf("day 365 added memory keys %+v, want one, announced ahead", memoryKeys)
	}
}

// usedOnlyAfterItsAnnounceTime checks a new server key is announced ahead of now, the old generation signs until the
// announce time, the new key refuses to sign before it, and is used from it on.
func usedOnlyAfterItsAnnounceTime(t *testing.T, store keystore.Store, added rotation.Added, now time.Time,
	before []cryptojob.KeyID,
) {
	t.Helper()
	announce := added.AnnounceAt
	if !announce.After(now) {
		t.Fatalf("the new server key is announced at %v, not ahead of day 90", announce)
	}
	for _, at := range []time.Time{now, announce.Add(-time.Second)} {
		if got := currentIDs(t, store, keystore.PurposeServerSigning, at); !sameIDs(got, before) {
			t.Fatalf("at %v the store signs with %v, want the old generation %v until the announce time", at, got,
				before)
		}
	}
	k, err := store.Get(context.Background(), added.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Signer(now); err == nil {
		t.Fatal("the new server key signed before its announce time")
	}
	if got := currentIDs(t, store, keystore.PurposeServerSigning, announce); sameIDs(got, before) {
		t.Fatal("after its announce time the new server key is still not used")
	}
}

func TestAC44OldPublicKeysAreKeptWithTheirDates(t *testing.T) {
	seeded := seed(t)
	store, c := seeded.store, &clock{}
	s := scheduleOn(t, store, c, nil)
	tickAt(t, s, c, 90)
	tickAt(t, s, c, 180)
	entries, err := store.List(context.Background(), keystore.PurposeServerSigning)
	if err != nil {
		t.Fatal(err)
	}
	generations := map[string]int{}
	for _, e := range entries {
		generations[e.Generation]++
		if len(e.Public) == 0 || e.ValidFrom.IsZero() || e.AnnounceAt == nil {
			t.Fatalf("key %s is listed without its public key or dates", e.ID)
		}
	}
	if len(generations) != 3 || generations["g0"] != len(loaded(t).Signing.LongLived) {
		t.Fatalf("listed generations %v, want the first one kept beside two newer", generations)
	}
}

func TestAC44AClockJumpPastTwoPeriodsAndTwoTicksAddOneKey(t *testing.T) {
	seeded := seed(t)
	store, c := seeded.store, &clock{}
	s := scheduleOn(t, store, c, nil)
	c.at(800)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var all []rotation.Added
	for range 4 {
		wg.Go(func() {
			added, err := s.Tick(context.Background())
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			all = append(all, added...)
			mu.Unlock()
		})
	}
	wg.Wait()
	server := ofPurpose(all, keystore.PurposeServerSigning)
	if len(server) != len(loaded(t).Signing.LongLived) || len(ofPurpose(all, keystore.PurposeMemorySeal)) != 1 {
		t.Fatalf("a jump of %d server periods and two memory periods with four ticks added %+v, want one of each",
			800/90, all)
	}
	if again := tickAt(t, s, c, 801); len(again) != 0 {
		t.Fatalf("the next tick added %+v", again)
	}
}

func sameIDs(a, b []cryptojob.KeyID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// sealAt seals a value as the guard does, under the ring's current key at a time.
func sealAt(t *testing.T, ring cryptojob.KeyRing, at time.Time, key wire.Key, field, value string) string {
	t.Helper()
	sealed, err := sealing.Seal(ring, at, []byte(`"`+value+`"`), rotation.Bound(key, field))
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(sealed)
}

// openAt opens a sealed field and gives its plaintext.
func openAt(t *testing.T, ring cryptojob.KeyRing, at time.Time, key wire.Key, field string, text any) string {
	t.Helper()
	s, _ := text.(string)
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	plain, _, err := sealing.Open(at, data, rotation.Bound(key, field), ring)
	if err != nil {
		t.Fatalf("%s does not open: %v", key.SubjectDigest, err)
	}
	return string(plain)
}

func TestAC45AfterARotationNewDataIsSealedUnderTheNewKeyAndOldDataStillOpens(t *testing.T) {
	seeded := seed(t)
	store, c := seeded.store, &clock{}
	s := scheduleOn(t, store, c, nil)
	ring := keystore.Ring(store, keystore.PurposeMemorySeal)
	key := wire.Key{Tenant: tenant, Memory: notes, SubjectKind: kind, SubjectDigest: "d-old"}
	old := sealAt(t, ring, start().Add(day), key, "email", "ann@example.com")
	added := ofPurpose(tickAt(t, s, c, 365), keystore.PurposeMemorySeal)
	if len(added) != 1 {
		t.Fatalf("no memory key was added at day 365: %+v", added)
	}
	after := added[0].AnnounceAt
	fresh := sealAt(t, ring, after, key, "email", "bo@example.com")
	if id, _ := rotation.KeyOfValue(fresh); id != added[0].ID {
		t.Fatalf("new data is sealed under %s, want the new key %s", id, added[0].ID)
	}
	if id, _ := rotation.KeyOfValue(old); id != seeded.memoryID {
		t.Fatalf("old data names %s, want the old key %s", id, seeded.memoryID)
	}
	if got := openAt(t, ring, after, key, "email", old); got != `"ann@example.com"` {
		t.Fatalf("old data opened to %s", got)
	}
	if got := openAt(t, ring, after, key, "email", fresh); got != `"bo@example.com"` {
		t.Fatalf("new data opened to %s", got)
	}
	if bytes.Contains([]byte(fresh), []byte("bo@example.com")) {
		t.Fatal("the sealed value holds the plaintext")
	}
}

var errDown = errors.New("down")

// brokenStore is a key store whose chosen call fails.
type brokenStore struct {
	keystore.Store
	fail string
}

func (b brokenStore) err(call string) error {
	if b.fail == call {
		return errDown
	}
	return nil
}

func (b brokenStore) List(ctx context.Context, p keystore.Purpose) ([]keystore.Entry, error) {
	if err := b.err("List"); err != nil {
		return nil, err
	}
	return b.Store.List(ctx, p)
}

func (b brokenStore) Add(ctx context.Context, e keystore.Entry, material []byte) error {
	if err := b.err("Add"); err != nil {
		return err
	}
	return b.Store.Add(ctx, e, material)
}

func (b brokenStore) Current(ctx context.Context, p keystore.Purpose, now time.Time) ([]keystore.Key, error) {
	if err := b.err("Current"); err != nil {
		return nil, err
	}
	return b.Store.Current(ctx, p, now)
}

func (b brokenStore) MarkRetired(ctx context.Context, id cryptojob.KeyID, at time.Time) error {
	if err := b.err("MarkRetired"); err != nil {
		return err
	}
	return b.Store.MarkRetired(ctx, id, at)
}

type failingReader struct{ after int }

func (f *failingReader) Read(p []byte) (int, error) {
	if f.after <= 0 {
		return 0, errDown
	}
	f.after--
	return rand.Read(p)
}

func TestAC44AScheduleThatCannotListAddOrMakeAKeyStopsWithTheError(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fail  string
		days  int
		bytes *failingReader
		alg   string
	}{
		{name: "list", fail: "List", days: 90},
		{name: "add server", fail: "Add", days: 90},
		{name: "add memory", fail: "Add", days: 365},
		{name: "server material", days: 90, bytes: &failingReader{}},
		{name: "memory id", days: 365, bytes: &failingReader{}},
		{name: "memory material", days: 365, bytes: &failingReader{after: 1}},
		{name: "no sealing driver", days: 365, alg: "no-such-cipher"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seeded := seed(t)
			c := &clock{}
			s := scheduleOn(t, brokenStore{Store: seeded.store}, c, nil)
			if tc.name == "add memory" || tc.name == "memory id" || tc.name == "memory material" ||
				tc.alg != "" {
				tickAt(t, s, c, 360)
			}
			s.Store = brokenStore{Store: seeded.store, fail: tc.fail}
			if tc.bytes != nil {
				s.Random = tc.bytes
			}
			if tc.alg != "" {
				changed := *loaded(t)
				changed.Sealing.Cipher = tc.alg
				s.Suite = &changed
			}
			c.at(tc.days)
			if _, err := s.Tick(context.Background()); err == nil {
				t.Fatal("the tick did not fail")
			}
		})
	}
}

func TestAC44TheDefaultsAnnounceAWeekAheadFromSystemRandomness(t *testing.T) {
	seeded := seed(t)
	c := &clock{}
	s := &rotation.Schedule{Store: seeded.store, Suite: loaded(t), Now: c.Now}
	c.at(365)
	added, err := s.Tick(context.Background())
	if err != nil || len(added) == 0 || !added[0].AnnounceAt.Equal(c.Now().Add(rotation.DefaultAnnounceLead)) {
		t.Fatalf("added %+v (%v), want keys announced a week ahead", added, err)
	}
	none := &rotation.Schedule{Store: keystore.Open(keystore.Memory()), Suite: loaded(t), Now: c.Now}
	if added, err := none.Tick(context.Background()); err != nil || len(added) != 0 {
		t.Fatalf("a store with no keys gained %+v (%v); its first keys come from start-up", added, err)
	}
	broken := scheduleOn(t, brokenStore{Store: seeded.store, fail: "Current"}, c, nil)
	if _, err := broken.Tick(context.Background()); err != nil {
		t.Fatalf("a store that cannot name its current key still ticks: %v", err)
	}
}

func TestAC45AFieldThatIsNotSealedTextNamesNoKey(t *testing.T) {
	tagged := base64.StdEncoding.EncodeToString([]byte{0xB5, 0x53, 0x01, 0x01})
	zero := base64.StdEncoding.EncodeToString([]byte{0xB5, 0x53, 0x01, 0x01, 0x00, 0x01})
	short := base64.StdEncoding.EncodeToString([]byte{0xB5, 0x53, 0x01, 0x01, 0x05, 's'})
	for _, value := range []any{3, "not base64!", tagged, zero, short} {
		if id, ok := rotation.KeyOfValue(value); ok {
			t.Errorf("%v names key %q", value, id)
		}
	}
	if id, ok := rotation.KeyOfValue(base64.StdEncoding.EncodeToString(make([]byte, 40))); !ok ||
		id != rotation.LegacyKey {
		t.Errorf("a value with no header counts as %q", id)
	}
}
