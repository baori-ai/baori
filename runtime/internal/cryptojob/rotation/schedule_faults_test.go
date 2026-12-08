package rotation_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
)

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
