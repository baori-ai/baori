package rotation_test

// @obligation AC-46 AC-47 AC-48 AC-49

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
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

func retirement(w *world, d wire.Driver, log *slog.Logger) rotation.Retirement {
	return rotation.Retirement{
		Store: w.store, Driver: d, Targets: targets(), Now: func() time.Time { return start().Add(4 * day) }, Log: log,
	}
}

func TestAC47RetiringIsRefusedWhileAnyValueUsesTheOldKey(t *testing.T) {
	const m = 13
	back := fake.New()
	w := newWorld(t, back, m)
	ctx := context.Background()
	refused(t, retirement(w, back, nil).Retire(ctx, w.memoryID), "13 sealed values use key "+string(w.memoryID))
	if _, err := sweepAt(w, &killed{Driver: back, after: 5}, nil).Run(ctx); !errors.Is(err, errKilled) {
		t.Fatal(err)
	}
	refused(t, retirement(w, back, nil).Retire(ctx, w.memoryID), "8 sealed values use key "+string(w.memoryID))
	refused(t, retirement(w, back, nil).Retire(ctx, newID), "is the current memory key")
	if k, _ := w.store.Get(ctx, w.memoryID); k.ValidTo != nil {
		t.Fatal("a refused retirement wrote a valid-to")
	}
	if _, err := sweepAt(w, back, nil).Run(ctx); err != nil {
		t.Fatal(err)
	}
	counts, err := rotation.FinalPass(ctx, back, targets(), start().Add(4*day))
	if err != nil || counts[w.memoryID] != 0 || counts[newID] != m {
		t.Fatalf("the final pass counted %v (%v)", counts, err)
	}
	if err := retirement(w, back, nil).Retire(ctx, w.memoryID); err != nil {
		t.Fatalf("after a final pass counting zero: %v", err)
	}
	retiredOnDay4(t, w, back)
}

// refused checks a retirement was refused with ErrInUse in a sentence holding want.
func refused(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, rotation.ErrInUse) || !strings.Contains(strings.ReplaceAll(err.Error(), "still ", ""), want) {
		t.Fatalf("got %v, want a refusal saying %q", err, want)
	}
}

// retiredOnDay4 checks the old key carries valid-to day 4 and the progress names only the new key.
func retiredOnDay4(t *testing.T, w *world, d wire.Driver) {
	t.Helper()
	k, _ := w.store.Get(context.Background(), w.memoryID)
	if k.ValidTo == nil || !k.ValidTo.Equal(start().Add(4*day)) {
		t.Fatalf("the retired key has valid-to %v", k.ValidTo)
	}
	progress, _ := rotation.LoadProgress(context.Background(), d)
	if len(progress.KeyIDs) != 1 || progress.KeyIDs[0] != newID {
		t.Fatalf("the progress record names key ids %v, want only %s", progress.KeyIDs, newID)
	}
}

func digestKeys(w *world) rotation.DigestKeyOf {
	return func(id cryptojob.KeyID) ([]byte, error) {
		material, ok := w.material[id]
		if !ok {
			return nil, cryptojob.ErrKeyNotFound
		}
		keys, err := memory.Derive(material)
		if err != nil {
			return nil, err
		}
		return keys.Digest, nil
	}
}

func TestAC48ErasureAndSubjectShowFindASubjectWrittenUnderAnOlderMemoryKey(t *testing.T) {
	back := fake.New()
	w := newWorld(t, back, 1)
	ctx, now := context.Background(), start().Add(3*day)
	subjects, err := rotation.Subjects(ctx, w.store, digestKeys(w), now, tenant, kind, "0")
	if err != nil || len(subjects) != 2 || subjects[0].SubjectDigest != digestOf(t, w.material[newID], "0") {
		t.Fatalf("subjects %+v (%v), want the digest under the new key first, then the old", subjects, err)
	}
	if _, err := sweepAt(w, back, nil).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := retirement(w, back, nil).Retire(ctx, w.memoryID); err != nil {
		t.Fatal(err)
	}
	subjects, err = rotation.Subjects(ctx, w.store, digestKeys(w), start().Add(5*day), tenant, kind, "0")
	if err != nil {
		t.Fatal(err)
	}
	shown, err := rotation.Find(ctx, back, subjects)
	if err != nil || len(shown) != 1 || shown[0].Key != w.keys[0] {
		t.Fatalf("subject show found %d records (%v), want the one under the older key", len(shown), err)
	}
	erased(t, back, subjects)
}

// erased erases a subject and checks the one record is gone.
func erased(t *testing.T, d wire.Driver, subjects []wire.Subject) {
	t.Helper()
	removed, err := rotation.Erase(context.Background(), d, subjects)
	if err != nil || removed != 1 {
		t.Fatalf("erasure removed %d (%v)", removed, err)
	}
	if left, _ := rotation.Find(context.Background(), d, subjects); len(left) != 0 {
		t.Fatalf("after erasure %d records are left", len(left))
	}
}

func TestAC48AFoundSubjectIsReKeyedInOneStepAndANewerRecordWins(t *testing.T) {
	back := fake.New()
	w := newWorld(t, back, 2)
	ctx, now := context.Background(), start().Add(3*day)
	old, _, _ := back.Get(ctx, w.keys[0])
	current := digestOf(t, w.material[newID], "0")
	result, err := rotation.Rekey(ctx, back, w.ring, now, old, current)
	if err != nil || result.Outcome != wire.OutcomeStored {
		t.Fatalf("re-keying: %+v (%v)", result, err)
	}
	moved := w.keys[0]
	moved.SubjectDigest = current
	record := movedHere(t, back, w.keys[0], moved)
	if id, _ := rotation.KeyOfValue(record.Body.Fields[field]); id != newID ||
		openAt(t, w.ring, now, moved, field, record.Body.Fields[field]) != `"`+valueOf(0)+`"` {
		t.Fatal("the re-keyed value is not under the new key and bound to the new digest")
	}
	second, _, _ := back.Get(ctx, w.keys[1])
	if lost, err := rotation.Rekey(ctx, back, w.ring, now, second, current); err != nil ||
		lost.Outcome != wire.OutcomeConflict {
		t.Fatalf("re-keying onto a newer record: %+v (%v), want the newer record to win", lost, err)
	}
	if kept := movedHere(t, back, w.keys[1], moved); kept.Version != record.Version {
		t.Fatal("the newer record did not win")
	}
}

// movedHere checks the record at from is gone and gives the one at to.
func movedHere(t *testing.T, d wire.Driver, from, to wire.Key) wire.Record {
	t.Helper()
	record, found, _ := d.Get(context.Background(), to)
	if _, left, _ := d.Get(context.Background(), from); left || !found {
		t.Fatalf("after re-keying the old record is left %v, the new one found %v", left, found)
	}
	return record
}

func TestAC48UpToEightOlderMemoryKeysAreKeptForTheSearch(t *testing.T) {
	seeded := seed(t)
	ctx := context.Background()
	for i := 1; i <= 10; i++ {
		from := start().Add(time.Duration(i) * day)
		if err := seeded.store.Add(ctx, keystore.Entry{
			ID: cryptojob.KeyID(fmt.Sprintf("s1:k%02d", i)), Algorithm: loaded(t).Sealing.Cipher,
			Purpose: keystore.PurposeMemorySeal, Generation: fmt.Sprint(i), ValidFrom: from, AnnounceAt: &from,
		}, randomBytes(t, 32)); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := rotation.Kept(ctx, seeded.store, start().Add(9*day))
	if err != nil || len(kept) != 1+rotation.MaxOlderKeys || rotation.MaxOlderKeys != 8 || kept[0].ID != "s1:k09" {
		t.Fatalf("kept %d keys (%v), want the current one and 8 older, none not yet announced", len(kept), err)
	}
}

func TestAC49RotationAndSweepLogsHoldKeyIDsAlgorithmsEventsAndCountsOnly(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	back := fake.New()
	w := newWorld(t, back, 13)
	c := &clock{}
	s := scheduleOn(t, w.store, c, log)
	for _, days := range []int{0, 2, 90, 93, 365} {
		tickAt(t, s, c, days)
	}
	if _, err := sweepAt(w, back, log).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	_ = retirement(w, back, log).Retire(context.Background(), newID)
	if err := retirement(w, back, log).Retire(context.Background(), w.memoryID); err != nil {
		t.Fatal(err)
	}
	events := onlyAllowedFields(t, buf.String())
	for _, want := range []string{
		rotation.EventAdded, rotation.EventAnnounced, rotation.EventFirstUsed, rotation.EventRetired, "page", "finished",
	} {
		if !events[want] {
			t.Errorf("no %q event was logged: %v", want, events)
		}
	}
	for _, f := range forbiddenIn(w, back) {
		if strings.Contains(buf.String(), f) {
			t.Errorf("the logs hold %q", f)
		}
	}
}

// onlyAllowedFields checks every log line carries only key ids, algorithms, events and counts, and gives the events.
func onlyAllowedFields(t *testing.T, text string) map[string]bool {
	t.Helper()
	allowed := map[string]bool{
		"time": true, "level": true, "msg": true, "event": true, "keyId": true, "algorithm": true, "resealed": true,
		"conflicts": true,
	}
	events := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("not a log line: %s", line)
		}
		for name := range entry {
			if !allowed[name] {
				t.Errorf("a log line carries %q: %s", name, line)
			}
		}
		events[fmt.Sprint(entry["event"])] = true
	}
	return events
}

// forbiddenIn lists what no log line may hold: personal values, tenants, memory names, digests, sealed text and key
// material.
func forbiddenIn(w *world, d wire.Driver) []string {
	forbidden := []string{"example.com", tenant, acme, notes, "hmac-sha256:", "person-"}
	for _, m := range w.material {
		forbidden = append(forbidden, hex.EncodeToString(m), base64.StdEncoding.EncodeToString(m))
	}
	for _, key := range w.keys {
		record, _, _ := d.Get(context.Background(), key)
		forbidden = append(forbidden, fmt.Sprint(record.Body.Fields[field]), key.SubjectDigest)
	}
	return forbidden
}

func TestFR56TheRelockScanAndAReplacingPutMatchTheMemoryWireContract(t *testing.T) {
	s, err := schema.CompileWithFormats("", wire.Schema(), plan.ContractSchema())
	if err != nil {
		t.Fatal(err)
	}
	digest := "hmac-sha256:" + strings.Repeat("ab", 32)
	key := wire.Key{Tenant: tenant, Memory: notes, SubjectKind: kind, SubjectDigest: digest}
	moved := key
	moved.SubjectDigest = "hmac-sha256:" + strings.Repeat("cd", 32)
	record := wire.Record{Key: key, Version: 1, Body: wire.Body{Fields: map[string]any{}, Envelope: wire.Envelope{
		Written: start(), Run: "run_1", Agent: "refund", AgentVersion: "1.0.0", Trust: map[string]string{},
		Ops: []string{"op_1"},
	}}}
	messages := []any{
		wire.RelockScan{Tenant: tenant, Memory: notes, Kind: kind, Limit: 50}.Request(),
		wire.RelockScan{Tenant: tenant, Memory: notes, Kind: kind, After: digest}.Request(),
		wire.RelockPage{Records: []wire.Record{record}, Next: digest}.Answer(),
		wire.RelockPage{Done: true}.Answer(),
		wire.Put{Key: moved, Body: record.Body, Replaces: &key}.Request(),
	}
	for i, message := range messages {
		data, _ := json.Marshal(message)
		var decoded any
		_ = json.Unmarshal(data, &decoded)
		if problems := s.Validate(decoded); len(problems) != 0 {
			t.Errorf("message %d %s: %v", i, data, problems)
		}
	}
	if wire.Calls()[len(wire.Calls())-1] != wire.CallScanRelock {
		t.Errorf("the calls %v do not end with scanRelock", wire.Calls())
	}
}

// brokenDriver is a memory driver whose chosen call fails, from its nth time on.
type brokenDriver struct {
	wire.Driver
	fail string
	from int
	mu   sync.Mutex
	seen int
}

func (b *brokenDriver) err(call string) error {
	if b.fail != call {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seen++
	if b.seen < b.from {
		return nil
	}
	return errDown
}

func (b *brokenDriver) Get(ctx context.Context, key wire.Key) (wire.Record, bool, error) {
	if err := b.err("Get"); err != nil {
		return wire.Record{}, false, err
	}
	return b.Driver.Get(ctx, key)
}

func (b *brokenDriver) PutIfVersion(ctx context.Context, put wire.Put) (wire.PutResult, error) {
	if err := b.err("PutIfVersion"); err != nil {
		return wire.PutResult{}, err
	}
	return b.Driver.PutIfVersion(ctx, put)
}

func (b *brokenDriver) ScanRelock(ctx context.Context, scan wire.RelockScan) (wire.RelockPage, error) {
	if err := b.err("ScanRelock"); err != nil {
		return wire.RelockPage{}, err
	}
	return b.Driver.ScanRelock(ctx, scan)
}

func (b *brokenDriver) ListSubject(ctx context.Context, subject wire.Subject) ([]wire.Record, error) {
	if err := b.err("ListSubject"); err != nil {
		return nil, err
	}
	return b.Driver.ListSubject(ctx, subject)
}

func (b *brokenDriver) DeleteSubject(ctx context.Context, subject wire.Subject) (int, error) {
	if err := b.err("DeleteSubject"); err != nil {
		return 0, err
	}
	return b.Driver.DeleteSubject(ctx, subject)
}

func TestAC46ASweepThatCannotReadSaveOrPageStopsAndLosesNothing(t *testing.T) {
	for _, tc := range []struct{ call string }{
		{"Get"}, {"PutIfVersion"}, {"ScanRelock"},
	} {
		for from := 1; from <= 6; from++ {
			t.Run(fmt.Sprintf("%s from %d", tc.call, from), func(t *testing.T) {
				back := fake.New()
				w := newWorld(t, back, 13)
				broken := &brokenDriver{Driver: back, fail: tc.call, from: from}
				if _, err := sweepAt(w, broken, nil).Run(context.Background()); (err == nil) != (broken.seen < from) {
					t.Fatalf("the sweep met %d calls of %s and answered %v", broken.seen, tc.call, err)
				}
				result, err := sweepAt(w, back, nil).Run(context.Background())
				if err != nil || result.Resealed != 13 {
					t.Fatalf("after the failure: %+v (%v)", result, err)
				}
				w.everyValueIsUnderTheNewKey(t, back)
			})
		}
	}
}

func TestAC46TheSweepRefusesADamagedProgressRecordAndAValueThatDoesNotOpen(t *testing.T) {
	ctx := context.Background()
	back := fake.New()
	w := newWorld(t, back, 1)
	if _, err := back.PutIfVersion(ctx, wire.Put{Key: rotation.ProgressKey(), Body: wire.Body{
		Fields: map[string]any{"progress": "not an object"},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sweepAt(w, back, nil).Run(ctx); err == nil {
		t.Fatal("a damaged progress record was read")
	}
	if _, err := rotation.FinalPass(ctx, back, targets(), start()); err == nil {
		t.Fatal("the final pass read a damaged progress record")
	}
	other := fake.New()
	stray := newWorld(t, other, 2)
	record, _, _ := other.Get(ctx, stray.keys[0])
	record.Body.Fields[field] = sealAt(t, w.ring, start().Add(day), record.Key, field, "x")
	if _, err := other.PutIfVersion(ctx, wire.Put{Key: record.Key, Expected: 1, Body: record.Body}); err != nil {
		t.Fatal(err)
	}
	if _, err := sweepAt(stray, other, nil).Run(ctx); err == nil || !strings.Contains(err.Error(), "s1:day-zero") {
		t.Fatalf("a value under a key the store does not hold: %v, want a refusal naming its key id", err)
	}
	if _, err := rotation.Rekey(ctx, other, stray.ring, start(), record, "elsewhere"); err == nil {
		t.Fatal("a value that does not open was re-keyed")
	}
	none := &world{seeded: &seeded{store: keystore.Open(keystore.Memory())}}
	none.ring = keystore.Ring(none.store, keystore.PurposeMemorySeal)
	if _, err := sweepAt(none, fake.New(), nil).Run(ctx); err == nil {
		t.Fatal("a sweep with no memory key ran")
	}
}

func TestAC46TwoSweepsNeverBothAdvanceOneCursor(t *testing.T) {
	ctx := context.Background()
	back := fake.New()
	w := newWorld(t, back, 13)
	racing := &racer{Driver: back}
	if _, err := sweepAt(w, racing, nil).Run(ctx); !errors.Is(err, rotation.ErrProgressMoved) {
		t.Fatalf("got %v, want the second sweep to find the progress moved", err)
	}
	if result, err := sweepAt(w, back, nil).Run(ctx); err != nil || result.Resealed != 13 {
		t.Fatalf("after the race: %+v (%v)", result, err)
	}
}

// racer saves another sweep's progress just before this one first saves.
type racer struct {
	wire.Driver
	once sync.Once
}

func (r *racer) PutIfVersion(ctx context.Context, put wire.Put) (wire.PutResult, error) {
	if put.Key == rotation.ProgressKey() {
		r.once.Do(func() { _, _ = r.Driver.PutIfVersion(ctx, put) })
	}
	return r.Driver.PutIfVersion(ctx, put)
}

func TestAC46TheSweepPausesBetweenPagesAndStopsWhenItsContextEnds(t *testing.T) {
	back := fake.New()
	w := newWorld(t, back, 13)
	s := sweepAt(w, back, nil)
	s.Sleep, s.Pause, s.Batch = nil, time.Millisecond, 5000
	if result, err := s.Run(context.Background()); err != nil || result.Resealed != 13 {
		t.Fatalf("a sweep with a large batch: %+v (%v)", result, err)
	}
	again := newWorld(t, fake.New(), 13)
	stopped := sweepAt(again, again.driver, nil)
	stopped.Sleep, stopped.Batch, stopped.Pause = nil, 0, 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := stopped.Run(ctx); err != nil {
		t.Fatalf("a sweep of one page per target never pauses: %v", err)
	}
	small := sweepAt(again, again.driver, nil)
	small.Sleep, small.Batch = nil, 1
	small.Ring = keystore.Ring(again.store, keystore.PurposeMemorySeal)
	if _, err := small.Run(ctx); err != nil {
		t.Fatalf("a finished sweep has nothing to page: %v", err)
	}
	fresh := newWorld(t, fake.New(), 13)
	paused := sweepAt(fresh, fresh.driver, nil)
	paused.Sleep, paused.Batch = nil, 2
	if _, err := paused.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled sweep: %v", err)
	}
}

func TestAC47RetirementRefusesAnUnknownOrOtherKeyAndStopsOnAFailure(t *testing.T) {
	ctx := context.Background()
	back := fake.New()
	w := newWorld(t, back, 1)
	if _, err := sweepAt(w, back, nil).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := retirement(w, back, nil).Retire(ctx, "s1:unknown"); err == nil {
		t.Fatal("an unknown key was retired")
	}
	server, _ := w.store.List(ctx, keystore.PurposeServerSigning)
	if err := retirement(w, back, nil).Retire(ctx, server[0].ID); !errors.Is(err, rotation.ErrInUse) {
		t.Fatalf("a server key was retired as a memory key: %v", err)
	}
	for _, fail := range []string{"Current", "MarkRetired"} {
		r := retirement(w, back, nil)
		r.Store = brokenStore{Store: w.store, fail: fail}
		if err := r.Retire(ctx, w.memoryID); !errors.Is(err, errDown) {
			t.Fatalf("%s failing: %v", fail, err)
		}
	}
	r := retirement(w, &brokenDriver{Driver: back, fail: "ScanRelock", from: 1}, nil)
	if err := r.Retire(ctx, w.memoryID); !errors.Is(err, errDown) {
		t.Fatalf("a final pass that cannot page: %v", err)
	}
	r = retirement(w, &brokenDriver{Driver: back, fail: "Get", from: 1}, nil)
	if err := r.Retire(ctx, w.memoryID); !errors.Is(err, errDown) {
		t.Fatalf("a final pass that cannot read its progress: %v", err)
	}
}

func TestAC47AnEnvironmentKeyIsNotRetiredWhileAValueWithNoHeaderIsLeft(t *testing.T) {
	ctx := context.Background()
	legacy := fake.New()
	lw := newWorld(t, legacy, 0)
	key := wire.Key{Tenant: tenant, Memory: notes, SubjectKind: kind, SubjectDigest: "d-legacy"}
	body := wire.Body{
		Fields:   map[string]any{field: base64.StdEncoding.EncodeToString(make([]byte, 40))},
		Envelope: wire.Envelope{Sealed: []string{field}},
	}
	if _, err := legacy.PutIfVersion(ctx, wire.Put{Key: key, Body: body}); err != nil {
		t.Fatal(err)
	}
	envKey := cryptojob.KeyID(keystore.EnvPrefix + "live")
	from := start()
	if err := lw.store.Add(ctx, keystore.Entry{
		ID: envKey, Algorithm: loaded(t).Sealing.Cipher, Purpose: keystore.PurposeMemorySeal, Generation: "env",
		ValidFrom: from, AnnounceAt: &from,
	}, randomBytes(t, 32)); err != nil {
		t.Fatal(err)
	}
	if err := retirement(lw, legacy, nil).Retire(ctx, envKey); !errors.Is(err, rotation.ErrInUse) {
		t.Fatalf("an environment key was retired while a value with no header is left: %v", err)
	}
}

func TestAC48TheSearchStopsWhenTheStoreOrDriverFails(t *testing.T) {
	ctx := context.Background()
	back := fake.New()
	w := newWorld(t, back, 1)
	now := start().Add(3 * day)
	if _, err := rotation.Subjects(ctx, brokenStore{Store: w.store, fail: "List"}, digestKeys(w), now, tenant,
		kind, "0"); !errors.Is(err, errDown) {
		t.Fatalf("a store that cannot list: %v", err)
	}
	noKeys := func(cryptojob.KeyID) ([]byte, error) { return nil, errDown }
	if _, err := rotation.Subjects(ctx, w.store, noKeys, now, tenant, kind, "0"); !errors.Is(err, errDown) {
		t.Fatalf("no digest key: %v", err)
	}
	subjects, _ := rotation.Subjects(ctx, w.store, digestKeys(w), now, tenant, kind, "0")
	if _, err := rotation.Find(ctx, &brokenDriver{Driver: back, fail: "ListSubject", from: 1}, subjects); err == nil {
		t.Fatal("a failing list was taken as empty")
	}
	if _, err := rotation.Erase(ctx, &brokenDriver{Driver: back, fail: "DeleteSubject", from: 1}, subjects); err == nil {
		t.Fatal("a failing erase was taken as done")
	}
}
