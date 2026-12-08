// Command standinegret is the stand-in Egret the compose connector profile runs beside docker/runtime and the
// connector (Egret build-brief section 36). Over HTTPS it issues single-use enrolment codes through egret/enrolcode,
// takes the connector's enrol request, confirms both fingerprints when the test says so, verifies every sync-call DSSE
// envelope under the enrolled server key with a nonce and sequence ledger so a replayed call is refused, answers a
// refused call with its code, keeps the last observed state, and answers each sync with the Egret statement and its
// key rotation (AF-D164), signed with its test statement key in the mode the test sets: good, wrong signature, rotated
// out, older, replay, a captured reply or a compact JWS. It serves no desired state, release, approval or calls: those
// travel on the runtime road. It is a test image and never part of a release.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/enrolcode"
)

// keyCode is the field a refusal or an issued code answers in.
// The keys of a refusal the stand-in answers: its code and the sentence that says the fix.
const (
	keyCode     = "code"
	keySentence = "sentence"
)

func main() {
	os.Exit(runMain(os.Args[1:], os.Getenv, listenAndServe))
}

func runMain(args []string, env func(string) string, run func(*http.Server) error) int {
	if len(args) > 0 && args[0] == "health" {
		return probe(or(env("BAORI_STANDIN_PROBE"), "127.0.0.1:8443"))
	}
	if err := serve(env, run); err != nil {
		fmt.Fprintln(os.Stderr, "standinegret:", err)
		return 1
	}
	return 0
}

// probe is the container healthcheck: the stand-in is healthy once its TLS port takes a connection.
func probe(addr string) int {
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return 1
	}
	_ = conn.Close()
	return 0
}

func listenAndServe(server *http.Server) error {
	return server.ListenAndServeTLS("", "")
}

// serve refuses to start when the effective GODEBUG turns the suite's key exchange off, and otherwise listens as a
// Baori listener does: TLS 1.3 only with the suite's post-quantum key exchange, so a client that offers less fails at
// the handshake.
func serve(env func(string) string, run func(*http.Server) error) error {
	stand, err := newStandIn(env, time.Now)
	if err != nil {
		return err
	}
	certificate, err := tls.X509KeyPair(decoded(env("BAORI_STANDIN_TLS_CERT")), decoded(env("BAORI_STANDIN_TLS_KEY")))
	if err != nil {
		return fmt.Errorf("the stand-in TLS pair does not load: %w", err)
	}
	info, _ := debug.ReadBuildInfo()
	cryptoSuite, loaded := suite.Load()
	config, err := transit.ServerForBaori(cryptoSuite, []tls.Certificate{certificate})
	if err := errors.Join(transit.Check(env, info), loaded, err); err != nil {
		return err
	}
	server := &http.Server{
		Addr: or(env("BAORI_STANDIN_ADDR"), ":8443"), Handler: stand.routes(), ReadHeaderTimeout: 5 * time.Second,
		TLSConfig: config,
	}
	return run(server)
}

// standIn is the stand-in's state: the code registry, the enrolled connector's server key entry, the ledger of sync
// calls, the documents, the mode's current reply and the first good reply captured, the last sync-call envelope, the
// last observed state, and counters the test reads.
type standIn struct {
	mu          sync.Mutex
	registry    *enrolcode.Registry
	docs        *documents
	ledger      egret.Ledger
	environment string
	documentFP  string
	connector   *dsse.Key
	reply       []byte
	captured    []byte
	lastCall    []byte
	observed    json.RawMessage
	// licences are the store licence envelopes every sync reply carries from now on, as the test set them; identity is
	// the server origin and name the connector enrolled with, when it sent them.
	licences []json.RawMessage
	identity serverIdentity
	audit    auditFeed
	syncs    int
	replays  int
	now      func() time.Time
}

func newStandIn(env func(string) string, now func() time.Time) (*standIn, error) {
	key, err := documentKeyOf(env("BAORI_STANDIN_DOCUMENT_KEY"))
	if err != nil {
		return nil, fmt.Errorf("the stand-in document key does not load: %w", err)
	}
	documentFP, _ := egret.Fingerprint(key.Public())
	environment := or(env("BAORI_STANDIN_ENVIRONMENT"), "production")
	docs, err := documentsOf(env, key, environment, now)
	if err != nil {
		return nil, fmt.Errorf("the stand-in statement signer does not load: %w", err)
	}
	none, _ := json.Marshal(egret.Reply{IntervalSeconds: 1, ContractVersion: egret.ContractVersion})
	return &standIn{
		registry: enrolcode.New(), docs: docs, environment: environment, documentFP: documentFP,
		reply: none, now: now, audit: auditFeed{company: env("BAORI_STANDIN_COMPANY")},
	}, nil
}

// documentsOf makes the stand-in's documents: under the ML-DSA-65 lock BAORI_STANDIN_LOCK_KEY holds, the one the
// connector pins with the statement key as Egret's key records, or under a fresh lock when none is set.
func documentsOf(env func(string) string, key cryptojob.PrivateKey, environment string,
	now func() time.Time,
) (*documents, error) {
	encoded := env("BAORI_STANDIN_LOCK_KEY")
	if encoded == "" {
		return newDocuments(key, environment, now)
	}
	pq, err := lockKeyOf(encoded, key)
	if err != nil {
		return nil, fmt.Errorf("the stand-in lock key does not load: %w", err)
	}
	return newLockedDocuments(key, pq, environment, now)
}

func (s *standIn) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /connector/enrol", s.enrol)
	mux.HandleFunc("POST /connector/sync", s.sync)
	mux.HandleFunc("POST /stand-in/codes", s.issue)
	mux.HandleFunc("POST /stand-in/confirm", s.confirm)
	mux.HandleFunc("POST /stand-in/mode", s.mode)
	mux.HandleFunc("POST /stand-in/licences", s.setLicences)
	mux.HandleFunc("POST /stand-in/replay-request", s.replayRequest)
	mux.HandleFunc("GET /stand-in/status", s.status)
	mux.HandleFunc("GET /stand-in/audit", s.auditReport)
	return mux
}

// codeEnrolRefused answers an enrol request out of shape or below the floor.
const codeEnrolRefused = "enrol-refused"

func (s *standIn) enrol(w http.ResponseWriter, r *http.Request) {
	var request egret.EnrolRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, egret.MaxBody)).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{keyCode: codeEnrolRefused})
		return
	}
	if !identityFits(request) {
		writeJSON(w, http.StatusBadRequest, map[string]string{keyCode: codeEnrolRefused})
		return
	}
	if _, err := request.Agree(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{keyCode: codeEnrolRefused})
		return
	}
	environment := or(request.Environment, s.environment)
	if err := s.registry.Redeem(environment, request.Code, request.PublicKey, s.now()); err != nil {
		writeJSON(w, http.StatusGone, map[string]string{keyCode: err.Error()})
		return
	}
	s.mu.Lock()
	s.identity = serverIdentity{Origin: request.ServerOrigin, Name: request.ServerName}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"document_fingerprint": s.documentFP})
}

// sync verifies the sync-call envelope through egret.VerifySyncCall under the enrolled server key, records it in the
// ledger and answers with the mode's reply. A sync before both fingerprints are confirmed is request-refused; a
// refused envelope is answered with its code and the sentence that says the fix, and changes nothing.
func (s *standIn) sync(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, egret.MaxBody))
	reply, err := s.accept(body)
	if errors.Is(err, errNotConfirmed) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{keyCode: "request-refused"})
		return
	}
	if err != nil {
		refuse(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(reply)
}

// errNotConfirmed is a sync before both fingerprints are confirmed.
var errNotConfirmed = errors.New("the enrolment is not confirmed")

// accept verifies and records a sync call under the lock and gives the reply to send. The reply, up to a sync reply's
// size, is written after the lock is let go, so a slow reader never holds up the test's own calls.
func (s *standIn) accept(body []byte) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.connectorKey()
	if key == nil {
		return nil, errNotConfirmed
	}
	call, ledger, err := egret.VerifySyncCall(*key, body, s.environment, s.ledger, s.now())
	if err != nil {
		return nil, err
	}
	s.ledger = ledger
	s.observed, _ = json.Marshal(call.Observed)
	s.syncs++
	s.lastCall = body
	s.audit.note(s.observed)
	reply, err := s.withLicences(s.reply)
	if err != nil {
		return nil, err
	}
	return s.audit.lay(reply)
}

// refuse answers a refused sync call with its code and sentence: a signature code as 401, any other as 409.
func refuse(w http.ResponseWriter, err error) {
	var refusal egret.Refusal
	if !errors.As(err, &refusal) {
		refusal = egret.Refusal{Code: string(dsse.CodeMalformedEnvelope)}
	}
	status := http.StatusConflict
	if egret.IsSignatureCode(refusal.Code) {
		status = http.StatusUnauthorized
	}
	writeJSON(w, status, map[string]string{keyCode: refusal.Code, keySentence: refusal.Sentence()})
}

// connectorKey is the key entry of the enrolled connector's server key, once both fingerprints are confirmed.
func (s *standIn) connectorKey() *dsse.Key {
	if s.connector != nil {
		return s.connector
	}
	pending, ok := s.registry.Enrolment(s.environment)
	if !ok || !pending.Confirmed {
		return nil
	}
	der, err := base64.StdEncoding.DecodeString(pending.PublicKey)
	if err != nil {
		return nil
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil
	}
	if key, err := egret.ServerKey(parsed); err == nil {
		s.connector = &key
	}
	return s.connector
}

func (s *standIn) issue(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{keyCode: s.registry.Issue(s.environment, s.now())})
}

func (s *standIn) confirm(w http.ResponseWriter, r *http.Request) {
	var person struct {
		Server   string `json:"server_fingerprint"`
		Document string `json:"document_fingerprint"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, egret.MaxBody)).Decode(&person)
	pending, _ := s.registry.Enrolment(s.environment)
	serverFP := fingerprintOf(pending.PublicKey)
	err := s.registry.Confirm(s.environment, person.Server, person.Document, serverFP, s.documentFP, s.now())
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{keyCode: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{keyCode: "enrol-complete"})
}

func fingerprintOf(publicKey string) string {
	der, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil {
		return ""
	}
	parsed, err := egret.ParsePublicKey(der)
	if err != nil {
		return ""
	}
	fp, _ := egret.Fingerprint(parsed)
	return fp
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func decoded(value string) []byte {
	if strings.HasPrefix(value, "-----") {
		return []byte(value)
	}
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return []byte(value)
	}
	return data
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
