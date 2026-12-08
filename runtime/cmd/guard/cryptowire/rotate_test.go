package cryptowire

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func TestTargetsAreEveryMemoryStepOfThePlansOnce(t *testing.T) {
	plans := t.TempDir()
	step := `{"kind":"memory","memory":"notes","subjectKind":"customer"}`
	writePlan(t, plans, "a.json", `{"steps":[`+step+`,{"kind":"branch","steps":[`+step+`]}]}`)
	writePlan(t, plans, "b.json", `{"steps":[{"kind":"memory","memory":"orders","subjectKind":"account"}]}`)
	writePlan(t, plans, "c.json", `broken`)
	if err := os.Mkdir(filepath.Join(plans, "d.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := Targets(plans)
	want := []rotation.Target{
		{Tenant: memory.DefaultTenant, Memory: notes, Kind: kindCustomer},
		{Tenant: memory.DefaultTenant, Memory: "orders", Kind: "account"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("targets %+v, want %+v", got, want)
	}
}

// sealedRecord puts one record whose personal field is sealed under ring.
func sealedRecord(t *testing.T, d wire.Driver, ring cryptojob.KeyRing, target rotation.Target) {
	t.Helper()
	key := wire.Key{Tenant: target.Tenant, Memory: target.Memory, SubjectKind: target.Kind, SubjectDigest: "d1"}
	sealed, err := sealing.Seal(ring, time.Now(), []byte(`"Ada"`), rotation.Bound(key, "name"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.PutIfVersion(context.Background(), wire.Put{Key: key, Body: wire.Body{
		Fields: map[string]any{"name": base64.StdEncoding.EncodeToString(sealed)},
		Envelope: wire.Envelope{
			Written: time.Now().UTC(), Run: "r", Agent: "a", Trust: map[string]string{}, Sealed: []string{"name"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRotateMovesValuesToTheNewestKeyAndRetiresTheOldOne(t *testing.T) {
	ctx := context.Background()
	clock := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	env := envOf(map[string]string{memory.KeyEnv: hexKey(1)})
	w := started(t, Config{Env: env, Now: func() time.Time { return clock }})
	d, target := fake.New(), rotation.Target{Tenant: memory.DefaultTenant, Memory: notes, Kind: kindCustomer}
	sealedRecord(t, d, w.MemoryRing(), target)
	if err := w.Rotate(ctx, d, []rotation.Target{target}); err != nil {
		t.Fatalf("an unkeyed round: %v", err)
	}
	if p, _ := rotation.LoadProgress(ctx, d); p.KeyID != "" {
		t.Fatal("the sweep ran before the sealer was keyed")
	}
	w.SealerKeyed()
	clock = clock.Add(400 * 24 * time.Hour)
	if err := w.Rotate(ctx, d, []rotation.Target{target}); err != nil {
		t.Fatalf("the round that adds a key: %v", err)
	}
	clock = clock.Add(8 * 24 * time.Hour)
	if err := w.Rotate(ctx, d, []rotation.Target{target}); err != nil {
		t.Fatalf("the round that sweeps: %v", err)
	}
	live, err := w.Store.Get(ctx, liveID)
	if err != nil || live.ValidTo == nil {
		t.Fatalf("the old key was not retired: %+v %v", live.ValidTo, err)
	}
	p, err := rotation.LoadProgress(ctx, d)
	if err != nil || p.KeyID == "s1:env-live" || p.Resealed != 1 {
		t.Fatalf("progress %+v %v", p, err)
	}
}

func TestRotateWithNoMemoryKeyOrNoStoreOnlyAddsKeys(t *testing.T) {
	ctx := context.Background()
	w := started(t, Config{})
	w.SealerKeyed()
	if err := w.Rotate(ctx, fake.New(), nil); err != nil {
		t.Fatalf("no memory key: %v", err)
	}
	if err := w.Rotate(ctx, nil, nil); err != nil {
		t.Fatalf("no memory store: %v", err)
	}
	w.schedule.Store = failing{w.Store}
	if err := w.Rotate(ctx, fake.New(), nil); err == nil {
		t.Fatal("a failing store was not reported")
	}
}

type failing struct{ keystore.Store }

func (failing) List(context.Context, keystore.Purpose) ([]keystore.Entry, error) {
	return nil, errors.New("store down")
}

func (failing) Current(context.Context, keystore.Purpose, time.Time) ([]keystore.Key, error) {
	return nil, errors.New("store down")
}

func TestRotateReportsAFailingSweepOrStore(t *testing.T) {
	ctx := context.Background()
	w := started(t, Config{Env: envOf(map[string]string{memory.KeyEnv: hexKey(1)})})
	w.SealerKeyed()
	target := rotation.Target{Tenant: memory.DefaultTenant, Memory: notes, Kind: kindCustomer}
	if err := w.Rotate(ctx, broken{fake.New()}, []rotation.Target{target}); err == nil {
		t.Fatal("a failing memory store was not reported")
	}
	held := w.Store
	w.Store = failing{held}
	if err := w.Rotate(ctx, fake.New(), nil); err == nil {
		t.Fatal("a failing key store was not reported")
	}
	w.Store = held
	if err := w.retire(ctx, fake.New(), nil, nil); err != nil {
		t.Fatalf("retire with nothing in use: %v", err)
	}
	w.Store = failing{held}
	if err := w.retire(ctx, fake.New(), nil, nil); err == nil {
		t.Fatal("a failing list was not reported")
	}
}

func TestRetireReportsAFailureOtherThanInUseAndSkipsKeysNotYetInUse(t *testing.T) {
	ctx := context.Background()
	clock := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	env := envOf(map[string]string{memory.KeyEnv: hexKey(1)})
	w := started(t, Config{Env: env, Now: func() time.Time { return clock }})
	clock = clock.Add(400 * 24 * time.Hour)
	if _, err := w.schedule.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(8 * 24 * time.Hour)
	current, err := w.Store.Current(ctx, keystore.PurposeMemorySeal, clock)
	if err != nil {
		t.Fatal(err)
	}
	targets := []rotation.Target{{Tenant: "t", Memory: "m", Kind: "k"}}
	if err := w.retire(ctx, broken{fake.New()}, targets, current); err == nil {
		t.Fatal("a failing final pass was not reported")
	}
	entries, _ := w.Store.List(ctx, keystore.PurposeMemorySeal)
	for _, e := range entries {
		if older(e, current, clock) == (e.ID != "s1:env-live") {
			t.Fatalf("key %s older %v", e.ID, older(e, current, clock))
		}
	}
}

// lockedBuffer is a log the round goroutine writes while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRunLogsAFailedRoundAndStopsWithTheContext(t *testing.T) {
	logged := &lockedBuffer{}
	w := started(t, Config{Log: slog.New(slog.NewJSONHandler(logged, nil))})
	w.schedule.Store = failing{w.Store}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx, fake.New(), nil, time.Millisecond); close(done) }()
	deadline := time.After(5 * time.Second)
	for !strings.Contains(logged.String(), "key change round") {
		select {
		case <-deadline:
			t.Fatal("no failed round was logged")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	<-done
}
