package rotation_test

// @obligation AC-46 AC-47 AC-48 AC-49

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const (
	tenant = "default"
	acme   = "acme"
	notes  = "customer-notes"
	orders = "order-notes"
	kind   = "customer"
	field  = "email"
	newID  = cryptojob.KeyID("s1:year-one")
)

func targets() []rotation.Target {
	return []rotation.Target{
		{Tenant: tenant, Memory: notes, Kind: kind},
		{Tenant: acme, Memory: orders, Kind: kind},
	}
}

// world is a key store with an old memory key and a newer one announced on day 2, a ring over it, and a driver
// holding values sealed under the old key on day 1.
type world struct {
	*seeded
	ring   cryptojob.KeyRing
	driver wire.Driver
	keys   []wire.Key
}

func (w *world) addNewKey(t *testing.T) {
	t.Helper()
	from, at := start().Add(day), start().Add(2*day)
	w.material[newID] = randomBytes(t, 32)
	if err := w.store.Add(context.Background(), keystore.Entry{
		ID: newID, Algorithm: loaded(t).Sealing.Cipher, Purpose: keystore.PurposeMemorySeal,
		Generation: string(newID), ValidFrom: from, AnnounceAt: &at,
	}, w.material[newID]); err != nil {
		t.Fatal(err)
	}
}

func digestOf(t *testing.T, material []byte, id string) string {
	t.Helper()
	return memorytest.Digest(t, memorytest.Derive(t, material).Digest, kind, id)
}

func valueOf(i int) string { return fmt.Sprintf("person-%02d@example.com", i) }

// fill writes values records: the first ten in the default tenant, the rest in acme, each with one sealed field and
// one field in clear, all sealed under the old key on day 1.
func (w *world) fill(t *testing.T, values int) {
	t.Helper()
	for i := range values {
		key := wire.Key{Tenant: tenant, Memory: notes, SubjectKind: kind}
		if i >= 10 {
			key = wire.Key{Tenant: acme, Memory: orders, SubjectKind: kind}
		}
		key.SubjectDigest = digestOf(t, w.material[w.memoryID], fmt.Sprint(i))
		body := wire.Body{
			Fields: map[string]any{field: sealAt(t, w.ring, start().Add(day), key, field, valueOf(i)), "visits": 3},
			Envelope: wire.Envelope{
				Written: start().Add(day), Run: "run_1", Agent: "refund",
				Trust: map[string]string{field: wire.TrustUntrusted}, Ops: []string{"op-1"}, Sealed: []string{field},
			},
		}
		if _, err := w.driver.PutIfVersion(context.Background(), wire.Put{Key: key, Body: body}); err != nil {
			t.Fatal(err)
		}
		w.keys = append(w.keys, key)
	}
}

func newWorld(t *testing.T, d wire.Driver, values int) *world {
	t.Helper()
	w := &world{seeded: seed(t), driver: d}
	w.ring = keystore.Ring(w.store, keystore.PurposeMemorySeal)
	w.fill(t, values)
	w.addNewKey(t)
	return w
}

// sweepAt is the sweep on day 3, after the new key's announce time, never pausing.
func sweepAt(w *world, d wire.Driver, log *slog.Logger) *rotation.Sweep {
	return &rotation.Sweep{
		Driver: d, Ring: w.ring, Targets: targets(), Now: func() time.Time { return start().Add(3 * day) }, Batch: 4,
		Sleep: func(context.Context, time.Duration) error { return nil }, Log: log,
	}
}

var errKilled = errors.New("the process was killed")

// killed is a driver that dies after a number of re-seal puts: every later call fails, as a stopped process makes
// no more calls.
type killed struct {
	wire.Driver
	mu    sync.Mutex
	after int
	puts  int
}

func (k *killed) dead() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.puts >= k.after
}

func (k *killed) PutIfVersion(ctx context.Context, put wire.Put) (wire.PutResult, error) {
	if k.dead() {
		return wire.PutResult{}, errKilled
	}
	result, err := k.Driver.PutIfVersion(ctx, put)
	if put.Key != rotation.ProgressKey() {
		k.mu.Lock()
		k.puts++
		k.mu.Unlock()
	}
	return result, err
}

func (k *killed) ScanRelock(ctx context.Context, scan wire.RelockScan) (wire.RelockPage, error) {
	if k.dead() {
		return wire.RelockPage{}, errKilled
	}
	return k.Driver.ScanRelock(ctx, scan)
}

// everyValueIsUnderTheNewKey checks each record opens to its value and its tag names the new key.
func (w *world) everyValueIsUnderTheNewKey(t *testing.T, d wire.Driver) {
	t.Helper()
	at := start().Add(3 * day)
	for i, key := range w.keys {
		record, found, err := d.Get(context.Background(), key)
		if err != nil || !found {
			t.Fatalf("value %d is lost (%v)", i, err)
		}
		if id, _ := rotation.KeyOfValue(record.Body.Fields[field]); id != newID {
			t.Fatalf("value %d names key %s, want %s", i, id, newID)
		}
		if got := openAt(t, w.ring, at, key, field, record.Body.Fields[field]); got != `"`+valueOf(i)+`"` {
			t.Fatalf("value %d opened to %s", i, got)
		}
	}
}

func TestAC46ASweepStoppedAfterNOfMValuesResumesAndReSealsExactlyM(t *testing.T) {
	const m = 13
	for n := range m + 1 {
		t.Run(fmt.Sprintf("stopped after %d", n), func(t *testing.T) {
			back := fake.New()
			w := newWorld(t, back, m)
			if _, err := sweepAt(w, &killed{Driver: back, after: n}, nil).Run(context.Background()); n < m &&
				!errors.Is(err, errKilled) {
				t.Fatalf("the first run was not stopped: %v", err)
			}
			resealedExactly(t, sweepAt(w, back, nil), m)
			w.everyValueIsUnderTheNewKey(t, back)
		})
	}
}

func TestAC46TheSweepResumesFromTheCursorSavedInADurableStoreAfterARestart(t *testing.T) {
	const m = 13
	path := filepath.Join(t.TempDir(), "baori.db")
	first := openDurable(t, path)
	back := first.Memory(embedded.Name)
	w := newWorld(t, back, m)
	if _, err := sweepAt(w, &killed{Driver: back, after: 6}, nil).Run(context.Background()); !errors.Is(err, errKilled) {
		t.Fatalf("the first run was not stopped: %v", err)
	}
	progress, err := rotation.LoadProgress(context.Background(), back)
	if err != nil || !progress.Running || len(progress.Tenants[tenant].Cursors) != 1 {
		t.Fatalf("saved progress %+v (%v), want a running sweep with a cursor", progress, err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again := openDurable(t, path)
	t.Cleanup(func() { _ = again.Close() })
	restarted := again.Memory(embedded.Name)
	resealedExactly(t, sweepAt(w, restarted, nil), m)
	w.everyValueIsUnderTheNewKey(t, restarted)
	progress, _ = rotation.LoadProgress(context.Background(), restarted)
	if progress.Running || !progress.Tenants[tenant].Done || !progress.Tenants[acme].Done {
		t.Fatalf("the finished sweep saved %+v", progress)
	}
	resealedExactly(t, sweepAt(w, restarted, nil), m)
}

func openDurable(t *testing.T, path string) *embedded.Store {
	t.Helper()
	s, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// resealedExactly runs a sweep to the end and checks it counted exactly m values re-sealed under the new key.
func resealedExactly(t *testing.T, s *rotation.Sweep, m int) {
	t.Helper()
	result, err := s.Run(context.Background())
	if err != nil || !result.Done || result.Resealed != m || result.KeyID != newID {
		t.Fatalf("got %+v (%v), want done with exactly %d re-sealed under %s", result, err, m, newID)
	}
}

// customer is a driver over which a customer writes the first record of the first page the sweep reads, under the
// new key, between the sweep's read and its put.
type customer struct {
	wire.Driver
	w    *world
	t    *testing.T
	once sync.Once
}

func (c *customer) ScanRelock(ctx context.Context, scan wire.RelockScan) (wire.RelockPage, error) {
	page, err := c.Driver.ScanRelock(ctx, scan)
	if err != nil || len(page.Records) == 0 {
		return page, err
	}
	c.once.Do(func() {
		record := page.Records[0]
		body := record.Body
		body.Fields = map[string]any{field: sealAt(c.t, c.w.ring, start().Add(3*day), record.Key, field, "new@example.com")}
		if result, err := c.PutIfVersion(ctx, wire.Put{
			Key: record.Key, Expected: record.Version, Body: body,
		}); err != nil || result.Outcome != wire.OutcomeStored {
			c.t.Errorf("the customer write failed: %+v %v", result, err)
		}
	})
	return page, nil
}

func TestAC46ACustomerWriteDuringTheSweepWinsAndIsNotSealedAgain(t *testing.T) {
	const m = 13
	back := fake.New()
	w := newWorld(t, back, m)
	result, err := sweepAt(w, &customer{Driver: back, w: w, t: t}, nil).Run(context.Background())
	if err != nil || result.Conflicts != 1 || result.Resealed != m-1 {
		t.Fatalf("got %+v (%v), want the customer's record skipped and %d re-sealed", result, err, m-1)
	}
	won := slicesIndex(t, w, back)
	record, _, _ := back.Get(context.Background(), w.keys[won])
	if got := openAt(t, w.ring, start().Add(3*day), w.keys[won], field, record.Body.Fields[field]); got !=
		`"new@example.com"` {
		t.Fatalf("the customer's write was overwritten: %s", got)
	}
}

// slicesIndex finds the record the customer wrote: the one whose value is not its own.
func slicesIndex(t *testing.T, w *world, d wire.Driver) int {
	t.Helper()
	for i, key := range w.keys {
		record, _, _ := d.Get(context.Background(), key)
		if openAt(t, w.ring, start().Add(3*day), key, field, record.Body.Fields[field]) != `"`+valueOf(i)+`"` {
			return i
		}
	}
	t.Fatal("no record holds the customer's write")
	return 0
}
