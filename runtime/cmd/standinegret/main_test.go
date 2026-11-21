package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

const keyTLSKey = "BAORI_STANDIN_TLS_KEY"

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	return key
}

func standInEnv(t *testing.T) (map[string]string, *ecdsa.PrivateKey) {
	t.Helper()
	doc := newKey(t)
	encoded, err := egret.MarshalKey(doc)
	if err != nil {
		t.Fatalf("marshalling: %v", err)
	}
	digest := "sha256:" + strings.Repeat("a", 64)
	return map[string]string{"BAORI_STANDIN_DOCUMENT_KEY": encoded, "BAORI_STANDIN_IMAGE_DIGEST": digest}, doc
}

func lookup(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func send(t *testing.T, server *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	data, _ := json.Marshal(body)
	request, _ := http.NewRequestWithContext(context.Background(), method, server.URL+path, bytes.NewReader(data))
	answer, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("calling %s: %v", path, err)
	}
	defer func() { _ = answer.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(answer.Body).Decode(&out)
	return answer.StatusCode, out
}

func post(t *testing.T, server *httptest.Server, path string, body any) map[string]any {
	t.Helper()
	_, out := send(t, server, http.MethodPost, path, body)
	return out
}

// enrolled is a stand-in with one connector enrolled and both fingerprints confirmed, with the client it syncs with.
func enrolled(t *testing.T) (*httptest.Server, *egret.Connector) {
	t.Helper()
	env, doc := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatalf("building the stand-in: %v", err)
	}
	server := httptest.NewTLSServer(stand.routes())
	t.Cleanup(server.Close)
	connectorKey := newKey(t)
	code, _ := post(t, server, "/stand-in/codes", nil)[keyCode].(string)
	enrolment, _ := egret.NewEnrolmentWithKey(connectorKey, code, doc.Public())
	request, _ := enrolment.Request()
	if out := post(t, server, "/connector/enrol", request); out["document_fingerprint"] == "" {
		t.Fatalf("the enrol request was refused: %v", out)
	}
	if out := post(t, server, "/connector/enrol", request); out[keyCode] != "enrol-code-used" {
		t.Fatalf("a used code enrolled again: %v", out)
	}
	client, _ := egret.NewClient(server.URL, connectorKey, wallClock{}, server.Client(), uniqueNonce())
	conn := egret.NewConnector(client, &egret.MemoryStore{}, wallClock{}, nil, nil)
	if reply, _, _ := conn.Sync(context.Background(), report()); reply.Status() != http.StatusUnauthorized {
		t.Fatalf("a sync before confirmation was accepted: %d", reply.Status())
	}
	serverFP, documentFP := enrolment.Fingerprints()
	wrong := map[string]string{"server_fingerprint": "x", "document_fingerprint": documentFP}
	if out := post(t, server, "/stand-in/confirm", wrong); out[keyCode] != "fingerprint-mismatch" {
		t.Fatalf("a wrong fingerprint confirmed: %v", out)
	}
	right := map[string]string{"server_fingerprint": serverFP, "document_fingerprint": documentFP}
	post(t, server, "/stand-in/confirm", right)
	return server, conn
}

func report() egret.ObservedState {
	return egret.ObservedState{Environment: "production", Health: egret.HealthOK, At: 1, ContractVersion: "1"}
}

// TestStandInEnrolsSyncsAndServesEachMode proves the stand-in issues a code, takes the enrol request, refuses a sync
// before both fingerprints are confirmed, verifies a signed sync and keeps the observed state, answers each mode with
// its document, replays a captured reply, and refuses a replayed request through its nonce log.
func TestStandInEnrolsSyncsAndServesEachMode(t *testing.T) {
	server, conn := enrolled(t)
	modes := []string{
		modeGood, modeWrongSignature, modeRotatedOut, modeOlder, modeReplay, modeOffList, modeGood, modeCaptured, modeNone,
	}
	for _, mode := range modes {
		post(t, server, "/stand-in/mode", map[string]string{"mode": mode})
		reply, _, err := conn.Sync(context.Background(), report())
		if err != nil || (reply.Desired == "") != (mode == modeNone) {
			t.Fatalf("a %s reply carried the wrong document: %+v %v", mode, reply, err)
		}
	}
	if out := post(t, server, "/stand-in/replay-request", nil); out["refused"] != true {
		t.Fatalf("a replayed request was not refused: %v", out)
	}
	_, got := send(t, server, http.MethodGet, "/stand-in/status", nil)
	if got["syncs"] != float64(9) || got["confirmed"] != true || got["replays_refused"] != float64(1) {
		t.Fatalf("the status did not count the syncs: %v", got)
	}
	if status, _ := send(t, server, http.MethodGet, "/healthz", nil); status != http.StatusOK {
		t.Fatalf("the stand-in was not healthy")
	}
	if out := post(t, server, "/connector/enrol", "not an object"); out[keyCode] != "enrol-refused" {
		t.Fatalf("a bad enrol body was taken: %v", out)
	}
}

type wallClock struct{}

func (wallClock) Now() time.Time                             { return time.Now() }
func (wallClock) Sleep(context.Context, time.Duration) error { return nil }

func uniqueNonce() func() string {
	n := 0
	return func() string {
		n++
		return "nonce-" + itoa(n)
	}
}

// tlsPair gives a certificate as base64 PEM and its key as PEM, from a test TLS server.
func tlsPair(t *testing.T) (string, string, string) {
	t.Helper()
	tlsServer := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(tlsServer.Close)
	certificate := tlsServer.TLS.Certificates[0]
	keyDER, _ := x509.MarshalPKCS8PrivateKey(certificate.PrivateKey)
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate[0]})
	key := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return base64.StdEncoding.EncodeToString(cert), string(key), tlsServer.Listener.Addr().String()
}

// TestServeLoadsTheTLSPairAndKeys proves serve refuses a bad document key and a bad TLS pair and hands a good server
// to the runner, the health probe tells an open port from a closed one, and the helpers read PEM or base64.
func TestServeLoadsTheTLSPairAndKeys(t *testing.T) {
	env, _ := standInEnv(t)
	cert, key, addr := tlsPair(t)
	env["BAORI_STANDIN_TLS_CERT"], env[keyTLSKey] = cert, key
	var handed *http.Server
	err := serve(lookup(env), func(s *http.Server) error { handed = s; return nil })
	if err != nil || handed.Addr != ":8443" {
		t.Fatalf("a good stand-in was not served: %v", err)
	}
	env[keyTLSKey] = "%%%"
	if serve(lookup(env), func(*http.Server) error { return nil }) == nil {
		t.Fatalf("a bad TLS pair was served")
	}
	if serve(lookup(nil), func(*http.Server) error { return errors.New("x") }) == nil {
		t.Fatalf("a bad document key was served")
	}
	probes(t, addr)
}

func probes(t *testing.T, addr string) {
	t.Helper()
	if runMain([]string{"health"}, lookup(map[string]string{"BAORI_STANDIN_PROBE": addr}), nil) != 0 {
		t.Fatalf("the probe did not find an open port")
	}
	if probe("127.0.0.1:1") != 1 || runMain(nil, lookup(nil), nil) != 1 {
		t.Fatalf("the probe found a closed port or a stand-in with no key started")
	}
	bad := &http.Server{Addr: "bad addr", ReadHeaderTimeout: time.Second}
	if fingerprintOf("%%%") != "" || fingerprintOf("AAAA") != "" || listenAndServe(bad) == nil {
		t.Fatalf("a broken key gave a fingerprint or a bad address served")
	}
}
