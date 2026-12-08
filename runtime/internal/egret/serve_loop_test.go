package egret

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// confirmedEnv pre-seeds the state file with a server key and sets the document key and the two expected fingerprints
// a person confirmed out of band, so buildConnector and run trust the connector on this run.
func confirmedEnv(t *testing.T, statePath string) map[string]string {
	t.Helper()
	serverKey, docKey := newKey(t), newKey(t)
	encoded, err := MarshalKey(serverKey)
	if err != nil {
		t.Fatalf("marshalling the server key: %v", err)
	}
	if err := NewFileStore(statePath).Save(State{ServerKey: encoded}); err != nil {
		t.Fatalf("seeding the state: %v", err)
	}
	serverFP, _ := Fingerprint(serverKey.Public())
	docFP, _ := Fingerprint(docKey.Public())
	values := goodEnv(t, statePath)
	values["BAORI_EGRET_DOCUMENT_KEY"] = pkixBase64(t, docKey.Public())
	values["BAORI_EXPECT_SERVER_FINGERPRINT"] = serverFP
	values["BAORI_EXPECT_DOCUMENT_FINGERPRINT"] = docFP
	return values
}

// cancelClock cancels its context the second time the loop sleeps, after the first wait, so the loop runs exactly one
// sync and then returns.
type cancelClock struct {
	now    time.Time
	cancel context.CancelFunc
	sleeps *int
}

func newCancelClock(now time.Time, cancel context.CancelFunc) cancelClock {
	return cancelClock{now: now, cancel: cancel, sleeps: new(int)}
}

func (c cancelClock) Now() time.Time { return c.now }

func (c cancelClock) Sleep(context.Context, time.Duration) error {
	*c.sleeps++
	if *c.sleeps > 1 {
		c.cancel()
	}
	return nil
}

// TestLoopSyncsOnceThenReturns proves the loop reports observed state once and returns on a cancelled context: the
// stand-in Egret sees exactly one sync and the loop ends cleanly.
func TestLoopSyncsOnceThenReturns(t *testing.T) {
	var syncs int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/connector/sync" {
			atomic.AddInt32(&syncs, 1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"interval_seconds": 1, keyContract: ContractVersion})
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	clock := newCancelClock(time.Unix(1000, 0), cancel)
	client, err := NewClient(server.URL, requestKey(t), clock, server.Client(), func() string { return "nonce" })
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	conn := NewConnector(client, &MemoryStore{}, clock, wakes.Inside{}, nil)
	cfg := serveConfig{environment: envProduction, release: "r1"}
	if err := loop(ctx, conn, cfg, clock); err != nil {
		t.Fatalf("the loop returned an error: %v", err)
	}
	if got := atomic.LoadInt32(&syncs); got != 1 {
		t.Fatalf("the stand-in Egret saw %d syncs, want exactly 1", got)
	}
}

// @obligation AC-12
// AC-12: a fresh install stays untrusted and applies no document until a person confirms both fingerprints out of band,
// it never confirms the values it computed itself, and a mismatch is refused.
func TestAc12FingerprintsConfirmedOutOfBand(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	clock := fixedClock{now: time.Unix(1000, 0)}
	env := goodEnv(t, statePath)
	cfg, err := readConfig(envOf(env))
	if err != nil {
		t.Fatalf("reading the config: %v", err)
	}
	if _, err := buildConnector(context.Background(), cfg, clock); err != nil {
		t.Fatalf("a fresh install failed to build: %v", err)
	}
	pending, _ := NewFileStore(statePath).Load()
	if pending.Trust != Pending || pending.ServerKey == "" {
		t.Fatalf("a fresh install confirmed itself or lost its key: %+v", pending)
	}
	key, _ := ParseKey(pending.ServerKey)
	serverFP, _ := Fingerprint(key.Public())
	docFP, _ := Fingerprint(cfg.documentKey)
	env["BAORI_EXPECT_SERVER_FINGERPRINT"] = serverFP
	env["BAORI_EXPECT_DOCUMENT_FINGERPRINT"] = "sha256 wrong"
	bad, _ := readConfig(envOf(env))
	if _, err := buildConnector(context.Background(), bad, clock); !errors.Is(err, ErrRefused) {
		t.Fatalf("a mismatch was not refused: %v", err)
	}
	if s, _ := NewFileStore(statePath).Load(); s.Trust != Pending {
		t.Fatalf("a mismatch granted trust")
	}
	env["BAORI_EXPECT_DOCUMENT_FINGERPRINT"] = docFP
	good, _ := readConfig(envOf(env))
	if _, err := buildConnector(context.Background(), good, clock); err != nil {
		t.Fatalf("a confirmed install was refused: %v", err)
	}
	if s, _ := NewFileStore(statePath).Load(); s.Trust != Confirmed {
		t.Fatalf("a confirmed install did not trust: %+v", s)
	}
}

// @obligation AC-28
// AC-28: an install where the person never confirms stays untrusted, applies nothing, and a later re-run cannot grant
// trust without a fresh confirmation.
func TestAc28AbandonedEnrolmentStaysUntrusted(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	clock := fixedClock{now: time.Unix(1000, 0)}
	cfg, err := readConfig(envOf(goodEnv(t, statePath)))
	if err != nil {
		t.Fatalf("reading the config: %v", err)
	}
	if _, err := buildConnector(context.Background(), cfg, clock); err != nil {
		t.Fatalf("the install failed to build: %v", err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if _, err := buildConnector(context.Background(), cfg, clock); err != nil {
			t.Fatalf("a re-run failed to build: %v", err)
		}
		state, _ := NewFileStore(statePath).Load()
		if state.Trust != Pending {
			t.Fatalf("a re-run granted trust without a fresh confirmation")
		}
		if state.Accepts(DesiredStream, Seq(2)) {
			t.Fatalf("an untrusted connector applied a document")
		}
	}
}

// @obligation AC-23
// AC-23: the enrolment code and the pinned document key come from the managed secret store at the documented value for
// the environment, and the connector enrols and trusts a document from them.
func TestAc23SecretsFromManagedStore(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	serverKey, docKey := newKey(t), newKey(t)
	encoded, _ := MarshalKey(serverKey)
	if err := NewFileStore(statePath).Save(State{ServerKey: encoded}); err != nil {
		t.Fatalf("seeding the state: %v", err)
	}
	serverFP, _ := Fingerprint(serverKey.Public())
	docFP, _ := Fingerprint(docKey.Public())
	codeFile := filepath.Join(dir, "code")
	keyFile := filepath.Join(dir, "document-key")
	if err := writeFile(codeFile, enrolCode); err != nil {
		t.Fatalf("writing the code secret: %v", err)
	}
	if err := writeFile(keyFile, pkixBase64(t, docKey.Public())); err != nil {
		t.Fatalf("writing the key secret: %v", err)
	}
	env := map[string]string{
		keyEgretAddr: egretAddr, "BAORI_ENROL_CODE_FILE": codeFile,
		"BAORI_EGRET_DOCUMENT_KEY_FILE": keyFile, keyConnState: statePath,
		"BAORI_EXPECT_SERVER_FINGERPRINT": serverFP, "BAORI_EXPECT_DOCUMENT_FINGERPRINT": docFP,
		"BAORI_ENVIRONMENT": envProduction, "BAORI_RELEASE": "r1",
	}
	cfg, err := readConfig(envOf(env))
	if err != nil || cfg.code != enrolCode {
		t.Fatalf("the config did not come from the secret store: %q %v", cfg.code, err)
	}
	if _, err := buildConnector(context.Background(), cfg, fixedClock{now: time.Unix(1000, 0)}); err != nil {
		t.Fatalf("the connector could not enrol from the secret store: %v", err)
	}
	if s, _ := NewFileStore(statePath).Load(); s.Trust != Confirmed {
		t.Fatalf("the connector did not trust from the secret store: %+v", s)
	}
}

// @obligation AC-20
// AC-20: a run driven through POST /api/runs while someone waits reaches the connector as the Fast flag Egret sets in
// the sync reply, and the real loop opens the five-minute fast window from it, with no inbound connection and no direct
// BeginFast call.
func TestAc20WaitingRunOpensFastWindow(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"interval_seconds": 1, "fast": true, keyContract: ContractVersion})
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	clock := newCancelClock(time.Unix(1000, 0), cancel)
	client, err := NewClient(server.URL, requestKey(t), clock, server.Client(), func() string { return "n" })
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	conn := NewConnector(client, &MemoryStore{}, clock, wakes.Inside{}, noSpread())
	if err := loop(ctx, conn, serveConfig{environment: envProduction}, clock); err != nil {
		t.Fatalf("the loop returned an error: %v", err)
	}
	if conn.Next(Reply{IntervalSeconds: 120}, clock.now.Add(time.Minute)) != fastInterval {
		t.Fatalf("a waiting run did not open the fast window through the sync reply")
	}
}

// deadAddress returns an HTTPS address on a port nothing listens on, so a sync fails fast with connection refused.
func deadAddress(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a port: %v", err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	return "https://" + address
}

// TestRunSyncsThenStopsOnContext proves run reads its configuration, builds the connector and enters the sync loop,
// reports a sync it cannot reach Egret for, and returns cleanly when the context is cancelled, with no real wait and no
// operating-system signal.
func TestRunSyncsThenStopsOnContext(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	values := confirmedEnv(t, statePath)
	values[keyEgretAddr] = deadAddress(t)

	ctx, cancel := context.WithCancel(context.Background())
	clock := newCancelClock(time.Unix(1000, 0), cancel)
	if err := run(ctx, envOf(values), clock, nil); err != nil {
		t.Fatalf("run returned an error on a clean stop: %v", err)
	}
	state, err := NewFileStore(statePath).Load()
	if err != nil || state.Trust != Confirmed {
		t.Fatalf("run did not save a confirmed state: %+v err=%v", state, err)
	}
}

// @obligation AC-20
// TestSyncJitterHonoursInterval proves many connectors restarting at once with a reply interval of 30 seconds each
// wait the interval plus a random jitter, never below it and not all the same, spread their first sync, and back off
// with jitter on a failure.
func TestSyncJitterHonoursInterval(t *testing.T) {
	now := time.Unix(1000, 0)
	waits, firsts, backoffs := map[time.Duration]bool{}, map[time.Duration]bool{}, map[time.Duration]bool{}
	for i := 0; i < 50; i++ {
		wait, first, backoff := restartWaits(t, float64(i)/50, now)
		waits[wait], firsts[first], backoffs[backoff] = true, true, true
	}
	if len(waits) < 40 || len(firsts) < 40 || len(backoffs) < 40 {
		t.Fatalf("restarting connectors did not spread: %d %d %d", len(waits), len(firsts), len(backoffs))
	}
	if NewConnector(nil, &MemoryStore{}, fixedClock{}, wakes.Inside{}, nil).FirstWait() != minBackoff/2 {
		t.Fatalf("a connector with no random source did not take the middle")
	}
}

// restartWaits is one restarting connector's waits at a random draw: after a reply of 30 seconds, before its first
// sync, and after a failure, each checked against its bounds.
func restartWaits(t *testing.T, draw float64, now time.Time) (time.Duration, time.Duration, time.Duration) {
	t.Helper()
	conn := NewConnector(nil, &MemoryStore{}, fixedClock{now: now}, wakes.Inside{}, func() float64 { return draw })
	wait := conn.Next(Reply{IntervalSeconds: 30}, now)
	first := conn.FirstWait()
	backoff := conn.Backoff(Reply{}, now)
	if wait < 30*time.Second || wait > 33*time.Second || first < 0 || first >= minBackoff || backoff < minBackoff {
		t.Fatalf("a wait left its bounds: %v %v %v", wait, first, backoff)
	}
	return wait, first, backoff
}

// TestLoopAppliesEachReplyAndRecordsAContractRefusal proves the loop hands an accepted reply to the apply part,
// reads back the saved marks, observes through the observe part, and hands a contract-version refusal to the refusal
// recorder without applying it.
func TestLoopAppliesEachReplyAndRecordsAContractRefusal(t *testing.T) {
	versions := []string{"1", "9"}
	var served int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := atomic.AddInt32(&served, 1)
		_ = json.NewEncoder(w).Encode(map[string]any{"statement": tokenABC, keyContract: versions[(n-1)%2]})
	}))
	defer server.Close()
	client, err := NewClient(server.URL, requestKey(t), fixedClock{now: time.Unix(1000, 0)}, server.Client(),
		nonceSource())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	store := &MemoryStore{}
	_ = store.Save(State{Desired: Mark{Seq: 7, Hash: "h"}, Held: Held{DesiredSeq: 7, DesiredHash: "h"}})
	conn := NewConnector(client, store, fixedClock{now: time.Unix(1000, 0)}, wakes.Inside{}, noSpread())
	var applied []string
	var refused []error
	observed := 0
	cfg := serveConfig{environment: envProduction, parts: Parts{
		Apply:   func(_ context.Context, reply Reply) { applied = append(applied, reply.Statement) },
		Refused: func(err error) { refused = append(refused, err) },
		Observe: func(_ context.Context, base ObservedState, _ time.Time) ObservedState { observed++; return base },
	}}
	clock := fixedClock{now: time.Unix(1000, 0)}
	syncOnce(context.Background(), conn, cfg, clock)
	syncOnce(context.Background(), conn, cfg, clock)
	if len(applied) != 1 || applied[0] != tokenABC || len(refused) != 1 || observed != 2 {
		t.Fatalf("the loop did not apply, observe and refuse as wired: %v %v %d", applied, refused, observed)
	}
	named := reasonOf(refused[0]) == "contract-version" && reasonOf(errors.New("x")) == "unreachable"
	if conn.syncReport.DesiredSeq != 7 || !named {
		t.Fatalf("the loop did not read back the saved marks or name the reason: %+v", conn.syncReport)
	}
}
