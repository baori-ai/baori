package main

import (
	"bytes"
	"context"
	"crypto"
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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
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
	return map[string]string{"BAORI_STANDIN_DOCUMENT_KEY": encoded}, doc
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

// rig is a stand-in with one connector enrolled and both fingerprints confirmed: its server, the connector that syncs
// with it, the stand-in's document key and the stand-in itself.
type rig struct {
	server *httptest.Server
	conn   *egret.Connector
	doc    *ecdsa.PrivateKey
	stand  *standIn
}

func enrolled(t *testing.T) rig {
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
	enrolment, _ := egret.NewEnrolmentWithKey(cryptojob.FromECDSA(connectorKey, ""), code, doc.Public())
	request, _ := enrolment.Request()
	if out := post(t, server, "/connector/enrol", request); out["document_fingerprint"] == "" {
		t.Fatalf("the enrol request was refused: %v", out)
	}
	if out := post(t, server, "/connector/enrol", request); out[keyCode] != "enrol-code-used" {
		t.Fatalf("a used code enrolled again: %v", out)
	}
	serverKey := cryptojob.FromECDSA(connectorKey, "")
	client, _ := egret.NewClient(server.URL, serverKey, wallClock{}, server.Client(), uniqueNonce())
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
	return rig{server: server, conn: conn, doc: doc, stand: stand}
}

func report() egret.ObservedState {
	return egret.ObservedState{Environment: "production", Health: egret.HealthOK, At: 1, ContractVersion: "1"}
}

// receiver checks what the connector checks of a statement and its key rotation: the DSSE signature under the pinned
// statement key, the closed statement shape and its window through egret.VerifyStatement, then the ledger's nonce and
// sequence; a rotation through Pinned.Rotate. It gives "applied" or the code.
type receiver struct {
	pinned egret.Pinned
	ledger egret.Ledger
}

func (r *receiver) take(raw string) (string, egret.EgretStatement) {
	now := time.Now()
	verified, statement, err := egret.VerifyStatement(r.pinned, raw, now)
	if err == nil {
		err = r.ledger.Admit("enrolment", verified, now)
	}
	if err != nil {
		return err.Error(), statement
	}
	r.ledger = r.ledger.Record("enrolment", verified, now)
	return applied, statement
}

// applied is what the receiver gives for a statement it accepts.
const applied = "applied"

// check takes one mode's reply and fails when the statement did not give the code the compose proofs expect. A good
// reply's key rotation must apply to the statement key, and no other mode's rotation is read.
func (r *receiver) check(t *testing.T, mode, want string, reply egret.Reply) {
	t.Helper()
	if (reply.Statement == "") != (mode == modeNone) {
		t.Fatalf("a %s reply carried the wrong document: %+v", mode, reply)
	}
	if mode == modeNone {
		return
	}
	if code, _ := r.take(reply.Statement); code != want {
		t.Fatalf("a %s statement gave %s, want %s", mode, code, want)
	}
	if mode == modeGood {
		if _, rotated, err := r.pinned.Rotate(reply.KeyRotation, time.Now(), 0); err != nil ||
			rotated.Key.KeyID != pinnedKid {
			t.Fatalf("a good reply's key rotation did not apply to the statement key: %v", err)
		}
	}
}

// @obligation AC-41
// @obligation UE-35
// TestStandInEnrolsSyncsAndServesEachMode proves the stand-in issues a code, takes the enrol request, refuses a sync
// before both fingerprints are confirmed, verifies each sync-call envelope and keeps the observed state, and answers
// each mode with the Egret statement the compose proofs expect the connector to apply or refuse: a good one applies
// with its key rotation, a wrong signature and a rotated-out key are signature codes, an older sequence is document-
// older, a reused nonce and a captured reply are document-replay, a JWS is jws-refused; a replayed sync call is refused
// by its ledger.
func TestStandInEnrolsSyncsAndServesEachMode(t *testing.T) {
	r := enrolled(t)
	server, conn, doc := r.server, r.conn, r.doc
	connector := &receiver{pinned: egret.NewPinned(nil, map[string]crypto.PublicKey{pinnedKid: doc.Public()})}
	want := []struct{ mode, code string }{
		{modeGood, applied},
		{modeWrongSignature, string(dsse.CodeChangedBytes)},
		{modeRotatedOut, string(dsse.CodeWrongKey)},
		{modeOlder, egret.ErrOlder.Code},
		{modeReplay, egret.ErrReplay.Code},
		{modeGood, applied},
		{modeCaptured, egret.ErrReplay.Code},
		{modeJWS, string(dsse.CodeJWSRefused)},
		{modeNone, ""},
	}
	for _, step := range want {
		post(t, server, "/stand-in/mode", map[string]string{"mode": step.mode})
		reply, _, err := conn.Sync(context.Background(), report())
		if err != nil {
			t.Fatalf("a sync in %s mode was refused: %v", step.mode, err)
		}
		connector.check(t, step.mode, step.code, reply)
	}
	if out := post(t, server, "/stand-in/replay-request", nil); out["refused"] != true {
		t.Fatalf("a replayed request was not refused: %v", out)
	}
	_, got := send(t, server, http.MethodGet, "/stand-in/status", nil)
	if got["syncs"] != float64(len(want)) || got["confirmed"] != true || got["replays_refused"] != float64(1) {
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
		return "nonce-" + strconv.Itoa(n)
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

// TestServeRefusesGODEBUGThatTurnsOffTheSuiteKeyExchange proves serve stops before running when GODEBUG turns off the
// post-quantum key exchange, naming the setting.
func TestServeRefusesGODEBUGThatTurnsOffTheSuiteKeyExchange(t *testing.T) {
	env, _ := standInEnv(t)
	cert, key, _ := tlsPair(t)
	env["BAORI_STANDIN_TLS_CERT"], env[keyTLSKey], env["GODEBUG"] = cert, key, "tlsmlkem=0"
	ran := false
	err := serve(lookup(env), func(*http.Server) error { ran = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "tlsmlkem=0") || ran {
		t.Fatalf("GODEBUG=tlsmlkem=0 gave %v (ran %v), want a refusal naming it", err, ran)
	}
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

// @obligation AC-48
// TestStandInRefusesAJWSOrReplayedSyncCall proves a sync call sent as a compact JWS is answered 401 with jws-refused
// and the sentence telling the operator to update, and a sync-call envelope offered twice is answered 409 with
// document-replay: the refused calls are not counted as syncs and change no observed state.
func TestStandInRefusesAJWSOrReplayedSyncCall(t *testing.T) {
	r := enrolled(t)
	server, conn := r.server, r.conn
	if _, _, err := conn.Sync(context.Background(), report()); err != nil {
		t.Fatalf("a good sync was refused: %v", err)
	}
	token, err := signing.SignJWT(newKey(t), "connector", map[string]any{"observed": report()})
	if err != nil {
		t.Fatalf("signing a JWS: %v", err)
	}
	status, out := sendRaw(t, server, []byte(token))
	sentence, _ := out["sentence"].(string)
	if status != http.StatusUnauthorized || out[keyCode] != string(dsse.CodeJWSRefused) ||
		!strings.Contains(sentence, "update the connector") {
		t.Fatalf("a JWS sync call was not refused with jws-refused: %d %v", status, out)
	}
	_, before := send(t, server, http.MethodGet, "/stand-in/status", nil)
	r.stand.mu.Lock()
	last := r.stand.lastCall
	r.stand.mu.Unlock()
	if status, out := sendRaw(t, server, last); status != http.StatusConflict || out[keyCode] != egret.ErrReplay.Code {
		t.Fatalf("a replayed sync call was not refused with document-replay: %d %v", status, out)
	}
	if _, after := send(t, server, http.MethodGet, "/stand-in/status", nil); after["syncs"] != before["syncs"] {
		t.Fatalf("a refused sync call was counted: %v %v", before, after)
	}
}

func sendRaw(t *testing.T, server *httptest.Server, body []byte) (int, map[string]any) {
	t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/connector/sync",
		bytes.NewReader(body))
	answer, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("calling sync: %v", err)
	}
	defer func() { _ = answer.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(answer.Body).Decode(&out)
	return answer.StatusCode, out
}
