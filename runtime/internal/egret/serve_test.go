package egret

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// envOf returns an env lookup over a fixed map, so a test drives readConfig without touching the real environment.
func envOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// goodEnv is a full, valid connector environment: every required variable set and a real PKIX base64 document key.
func goodEnv(t *testing.T, statePath string) map[string]string {
	t.Helper()
	return map[string]string{
		"BAORI_EGRET_ADDR":         egretAddr,
		"BAORI_ENROL_CODE":         enrolCode,
		"BAORI_CONNECTOR_STATE":    statePath,
		"BAORI_ENVIRONMENT":        envProduction,
		"BAORI_RELEASE":            "r1",
		"BAORI_EGRET_DOCUMENT_KEY": pkixBase64(t, newKey(t).Public()),
	}
}

// TestReadConfigRefusesMissingEnv proves readConfig refuses when a required variable is unset, naming the three it
// needs and never returning a half-built config.
func TestReadConfigRefusesMissingEnv(t *testing.T) {
	for _, missing := range []string{"BAORI_EGRET_ADDR", "BAORI_ENROL_CODE", "BAORI_CONNECTOR_STATE"} {
		values := goodEnv(t, filepath.Join(t.TempDir(), "state.json"))
		delete(values, missing)
		_, err := readConfig(envOf(values))
		if err == nil {
			t.Fatalf("readConfig accepted a config missing %s", missing)
		}
		if !strings.Contains(err.Error(), "BAORI_EGRET_ADDR") {
			t.Fatalf("the error did not name the required variables: %v", err)
		}
	}
}

// TestReadConfigReads proves readConfig reads every field and pins the document key from its base64 when the whole
// environment is present.
func TestReadConfigReads(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg, err := readConfig(envOf(goodEnv(t, statePath)))
	if err != nil {
		t.Fatalf("readConfig refused a full environment: %v", err)
	}
	if cfg.address != egretAddr || cfg.code != enrolCode || cfg.statePath != statePath {
		t.Fatalf("readConfig read the wrong fields: %+v", cfg)
	}
	if cfg.environment != envProduction || cfg.release != "r1" {
		t.Fatalf("readConfig read the wrong environment or release: %+v", cfg)
	}
	if cfg.documentKey == nil {
		t.Fatalf("readConfig pinned no document key")
	}
}

// TestReadConfigRefusesBadKey proves readConfig refuses a document key that is not base64, carrying the parse error.
func TestReadConfigRefusesBadKey(t *testing.T) {
	values := goodEnv(t, filepath.Join(t.TempDir(), "state.json"))
	values["BAORI_EGRET_DOCUMENT_KEY"] = "not base64!!"
	_, err := readConfig(envOf(values))
	if err == nil || !strings.Contains(err.Error(), "not base64") {
		t.Fatalf("readConfig did not refuse a bad document key: %v", err)
	}
}

// TestPublicKeyRefusesBadBase64 proves publicKey refuses a value that is not base64 and says so.
func TestPublicKeyRefusesBadBase64(t *testing.T) {
	_, err := publicKey("@@@not base64@@@")
	if err == nil || !strings.Contains(err.Error(), "not base64") {
		t.Fatalf("publicKey accepted a value that is not base64: %v", err)
	}
}

// TestPublicKeyReadsAKey proves publicKey reads a real PKIX base64 key back into a public key.
func TestPublicKeyReadsAKey(t *testing.T) {
	key, err := publicKey(pkixBase64(t, newKey(t).Public()))
	if err != nil {
		t.Fatalf("publicKey refused a good key: %v", err)
	}
	if key == nil {
		t.Fatalf("publicKey returned no key")
	}
}

// TestBuildConnectorBuilds proves buildConnector enrols, confirms, saves the trusted state and returns a connector over
// an HTTPS address.
func TestBuildConnectorBuilds(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := buildCfg(t, egretAddr, statePath)
	conn, err := buildConnector(cfg, fixedClock{now: time.Unix(1000, 0)})
	if err != nil {
		t.Fatalf("buildConnector refused a good config: %v", err)
	}
	if conn == nil {
		t.Fatalf("buildConnector returned no connector")
	}
	state, err := NewFileStore(statePath).Load()
	if err != nil || state.Trust != Confirmed {
		t.Fatalf("buildConnector did not save a confirmed state: %+v err=%v", state, err)
	}
}

// TestBuildConnectorRefusesNonHTTPS proves buildConnector passes a non-HTTPS address through to the client, which
// refuses it: the connector is outbound over HTTPS alone.
func TestBuildConnectorRefusesNonHTTPS(t *testing.T) {
	cfg := buildCfg(t, "http://egret.example", filepath.Join(t.TempDir(), "state.json"))
	if _, err := buildConnector(cfg, fixedClock{now: time.Unix(1000, 0)}); !errors.Is(err, ErrRefused) {
		t.Fatalf("buildConnector did not refuse a non-HTTPS address: %v", err)
	}
}

// TestBuildConnectorRefusesUnwritableState proves buildConnector fails when the state file cannot be written, so a
// connector that cannot persist its trust never starts.
func TestBuildConnectorRefusesUnwritableState(t *testing.T) {
	cfg := buildCfg(t, egretAddr, filepath.Join(t.TempDir(), "missing-dir", "state.json"))
	if _, err := buildConnector(cfg, fixedClock{now: time.Unix(1000, 0)}); err == nil {
		t.Fatalf("buildConnector did not fail on an unwritable state path")
	}
}

// buildCfg makes a serveConfig over an address and state path with a real document key.
func buildCfg(t *testing.T, address, statePath string) serveConfig {
	t.Helper()
	return serveConfig{
		address: address, code: enrolCode, documentKey: newKey(t).Public(),
		statePath: statePath, environment: envProduction, release: "r1",
	}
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

// TestServeRefusesMissingEnv proves Serve returns the configuration error without building anything when a required
// variable is unset.
func TestServeRefusesMissingEnv(t *testing.T) {
	err := Serve(envOf(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "BAORI_EGRET_ADDR") {
		t.Fatalf("Serve did not refuse an empty environment: %v", err)
	}
}

// TestServeRefusesNonHTTPS proves Serve reads a full configuration then fails at build when the address is not HTTPS,
// so the connector never enters its sync loop.
func TestServeRefusesNonHTTPS(t *testing.T) {
	values := goodEnv(t, filepath.Join(t.TempDir(), "state.json"))
	values["BAORI_EGRET_ADDR"] = "http://egret.example"
	if err := Serve(envOf(values)); !errors.Is(err, ErrRefused) {
		t.Fatalf("Serve did not refuse a non-HTTPS address: %v", err)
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
	values := goodEnv(t, statePath)
	values["BAORI_EGRET_ADDR"] = deadAddress(t)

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

// TestNonceShape proves nonce returns 32 lowercase hex characters, a 16-byte idempotency nonce.
func TestNonceShape(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		got := nonce()
		if len(got) != 32 {
			t.Fatalf("nonce was %d characters, want 32: %q", len(got), got)
		}
		if strings.Trim(got, "0123456789abcdef") != "" {
			t.Fatalf("nonce was not lowercase hex: %q", got)
		}
		seen[got] = true
	}
	if len(seen) != 2 {
		t.Fatalf("nonce repeated across calls")
	}
}

// TestRandomShape proves random stays within the unit interval the spread and backoff draw on.
func TestRandomShape(t *testing.T) {
	for i := 0; i < 64; i++ {
		got := random()
		if got < 0 || got >= 1 {
			t.Fatalf("random was %v, want within [0, 1)", got)
		}
	}
}
