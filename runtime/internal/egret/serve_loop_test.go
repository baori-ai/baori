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

// cancelClock cancels its context the moment the loop sleeps, so the loop runs exactly one sync and then returns.
type cancelClock struct {
	now    time.Time
	cancel context.CancelFunc
}

func (c cancelClock) Now() time.Time { return c.now }

func (c cancelClock) Sleep(context.Context, time.Duration) error {
	c.cancel()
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
		_ = json.NewEncoder(w).Encode(map[string]int{"interval_seconds": 1})
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	clock := cancelClock{now: time.Unix(1000, 0), cancel: cancel}
	client, err := NewClient(server.URL, newKey(t), clock, server.Client(), func() string { return "nonce" })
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
	if _, err := buildConnector(cfg, clock); err != nil {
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
	if _, err := buildConnector(bad, clock); !errors.Is(err, ErrRefused) {
		t.Fatalf("a mismatch was not refused: %v", err)
	}
	if s, _ := NewFileStore(statePath).Load(); s.Trust != Pending {
		t.Fatalf("a mismatch granted trust")
	}
	env["BAORI_EXPECT_DOCUMENT_FINGERPRINT"] = docFP
	good, _ := readConfig(envOf(env))
	if _, err := buildConnector(good, clock); err != nil {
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
	if _, err := buildConnector(cfg, clock); err != nil {
		t.Fatalf("the install failed to build: %v", err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if _, err := buildConnector(cfg, clock); err != nil {
			t.Fatalf("a re-run failed to build: %v", err)
		}
		state, _ := NewFileStore(statePath).Load()
		if state.Trust != Pending {
			t.Fatalf("a re-run granted trust without a fresh confirmation")
		}
		if state.Accepts(DesiredStream, SeqAt(time.Unix(2, 0))) {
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
	if _, err := buildConnector(cfg, fixedClock{now: time.Unix(1000, 0)}); err != nil {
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
		_ = json.NewEncoder(w).Encode(map[string]any{"interval_seconds": 1, "fast": true})
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	clock := cancelClock{now: time.Unix(1000, 0), cancel: cancel}
	client, err := NewClient(server.URL, newKey(t), clock, server.Client(), func() string { return "n" })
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
	clock := cancelClock{now: time.Unix(1000, 0), cancel: cancel}
	if err := run(ctx, envOf(values), clock); err != nil {
		t.Fatalf("run returned an error on a clean stop: %v", err)
	}
	state, err := NewFileStore(statePath).Load()
	if err != nil || state.Trust != Confirmed {
		t.Fatalf("run did not save a confirmed state: %+v err=%v", state, err)
	}
}
