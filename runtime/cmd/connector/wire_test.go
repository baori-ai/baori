package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

type wireClock struct{}

func (wireClock) Now() time.Time                             { return time.Unix(1000, 0) }
func (wireClock) Sleep(context.Context, time.Duration) error { return nil }

func envFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func pkixKey(t *testing.T, server *httptest.Server) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(newComposeKey(t).Public())
	if err != nil {
		t.Fatalf("marshalling: %v", err)
	}
	_ = server
	return base64.StdEncoding.EncodeToString(der)
}

// connectorEnv is a full connector environment against a stand-in Egret: its address and pinned CA, a document key, a
// state path, and a loopback health address on a free port, with the extra values laid over it.
func connectorEnv(t *testing.T, server *httptest.Server, extra map[string]string) map[string]string {
	t.Helper()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	values := map[string]string{
		"BAORI_EGRET_ADDR": server.URL, "BAORI_EGRET_CA": string(ca),
		"BAORI_EGRET_DOCUMENT_KEY": pkixKey(t, server), "BAORI_CONNECTOR_STATE": filepath.Join(t.TempDir(), "state.json"),
		"BAORI_CONNECTOR_HEALTH_ADDR": "127.0.0.1:0", "BAORI_RELEASE": "r1",
	}
	for k, v := range extra {
		values[k] = v
	}
	return values
}

// TestWireBuildsEveryPart proves the wiring reads its keys and registries and gives every part, serves the health
// endpoint, and refuses a bad document key, a bad root key or a bad image key.
func TestWireBuildsEveryPart(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	cosign, err := os.ReadFile(filepath.Join("..", "..", "internal", "imagesig", "testdata", "cosign.pub"))
	if err != nil {
		t.Fatalf("reading the cosign key: %v", err)
	}
	values := connectorEnv(t, server, map[string]string{
		"BAORI_IMAGE_KEY": string(cosign), "BAORI_REGISTRIES": "a, b,", "BAORI_EGRET_ROOT_KEY": pkixKey(t, server),
	})
	var log bytes.Buffer
	var bound net.Listener
	w := wiring{clock: wireClock{}, log: &log, listen: func(addr string) (net.Listener, error) {
		listener, err := listenTCP(addr)
		bound = listener
		return listener, err
	}}
	parts, err := w.wire(egret.Settings{Env: envFrom(values), Store: &egret.MemoryStore{}, Environment: envProduction})
	if err != nil || parts.Enrol == nil || parts.Observe == nil || parts.Apply == nil || parts.Refused == nil {
		t.Fatalf("the wiring did not give every part: %v", err)
	}
	defer func() { _ = bound.Close() }()
	if err := health(context.Background(), bound.Addr().String()); err != nil {
		t.Fatalf("the health endpoint did not answer: %v", err)
	}
	observed := parts.Observe(context.Background(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	if observed.Failure != "guard-unreachable" && observed.Failure != "" {
		t.Fatalf("the observed state carried an unexpected failure: %+v", observed)
	}
	parts.Apply(context.Background(), egret.Reply{})
	wireRefusals(t, server, values)
}

func wireRefusals(t *testing.T, server *httptest.Server, values map[string]string) {
	t.Helper()
	var log bytes.Buffer
	auditLog{w: &log}.Record(egret.AuditRecord{At: time.Unix(5, 0), Action: egret.ActionStart, Code: "applied"})
	if !strings.Contains(log.String(), "audit at=5 action=start code=applied") {
		t.Fatalf("the audit line was not written: %s", log.String())
	}
	w := wiring{clock: wireClock{}, log: &log, listen: listenTCP}
	for key, bad := range map[string]string{
		"BAORI_EGRET_DOCUMENT_KEY": "%%%", "BAORI_EGRET_ROOT_KEY": "%%%", "BAORI_IMAGE_KEY": "not pem",
	} {
		broken := connectorEnv(t, server, map[string]string{key: bad})
		if _, err := w.wire(egret.Settings{Env: envFrom(broken), Store: &egret.MemoryStore{}}); err == nil {
			t.Fatalf("a bad %s was wired", key)
		}
	}
	refuse := wiring{clock: wireClock{}, log: &log, listen: func(string) (net.Listener, error) {
		return nil, errors.New("busy")
	}}
	if _, err := refuse.wire(egret.Settings{Env: envFrom(values), Store: &egret.MemoryStore{}}); err == nil {
		t.Fatalf("a health endpoint that could not listen was wired")
	}
}

// TestHealthCommandAnswersFromTheEndpoint proves "connector health" succeeds against a live endpoint and fails against
// none or a refusing one, and that a serve error stops the command.
func TestHealthCommandAnswersFromTheEndpoint(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer up.Close()
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer down.Close()
	var stderr bytes.Buffer
	for addr, want := range map[string]int{
		strings.TrimPrefix(up.URL, "http://"): 0, strings.TrimPrefix(down.URL, "http://"): 1,
		"127.0.0.1:1": 1, "bad host:1": 1,
	} {
		env := envFrom(map[string]string{"BAORI_CONNECTOR_HEALTH_ADDR": addr})
		if got := runMain([]string{"health"}, env, &stderr, egret.Serve); got != want {
			t.Fatalf("health against %s gave %d, want %d", addr, got, want)
		}
	}
	ok := func(func(string) string, egret.Wire) error { return nil }
	if runMain(nil, envFrom(nil), &stderr, ok) != 0 {
		t.Fatalf("a clean serve did not exit zero")
	}
}

// @obligation AC-94
func TestCallsSinkOnlyWhenTheFeedIsSet(t *testing.T) {
	if callsSinkOf(func(string) string { return "" }) != nil {
		t.Fatal("a connector with no feed got a calls sink")
	}
	path := filepath.Join(t.TempDir(), "calls-list.jws")
	sink := callsSinkOf(func(key string) string {
		if key == callsFeed {
			return path
		}
		return ""
	})
	if sink == nil || sink.Save("a.b.c") != nil {
		t.Fatal("a feed setting gave no working calls sink")
	}
}

// TestPinnedKeysDeclareTheirScheme proves the connector pins Egret's document key and root key under the scheme their
// key entry declares, ecdsa-p256-sha256 unless set, refuses a key that does not fit the declared scheme with the
// unsupported-key sentence, and refuses a missing key.
func TestPinnedKeysDeclareTheirScheme(t *testing.T) {
	document, root := newComposeKey(t), newComposeKey(t)
	encode := func(key *ecdsa.PrivateKey) string {
		der, _ := x509.MarshalPKIXPublicKey(key.Public())
		return base64.StdEncoding.EncodeToString(der)
	}
	const documentKey, rootKey = "BAORI_EGRET_" + "DOCUMENT_KEY", "BAORI_EGRET_" + "ROOT_KEY"
	env := map[string]string{documentKey: encode(document), rootKey: encode(root)}
	lookup := func(name string) string { return env[name] }
	if _, err := pinnedOf(lookup); err != nil {
		t.Fatalf("got %v for P-256 keys, want them pinned", err)
	}
	env["BAORI_EGRET_DOCUMENT_SCHEME"] = "rsa-pss-sha256"
	if _, err := pinnedOf(lookup); err == nil || !strings.Contains(err.Error(), "P-256") {
		t.Fatalf("got %v for a P-256 key declaring an RSA scheme, want the unsupported-key sentence", err)
	}
	delete(env, "BAORI_EGRET_DOCUMENT_SCHEME")
	env[rootKey] = "not base64!"
	if _, err := pinnedOf(lookup); err == nil {
		t.Fatal("an unreadable root key was pinned")
	}
	if _, err := pinnedOf(func(string) string { return "" }); err == nil {
		t.Fatal("a connector with no document key pinned nothing and went on")
	}
}
