// Command standinegret is the stand-in Egret the compose connector profile runs beside docker/runtime and the
// connector (Egret build-brief section 36). Over HTTPS it issues single-use enrolment codes through egret/enrolcode,
// takes the connector's enrol request, confirms both fingerprints when the test says so, verifies every sync-call DSSE
// envelope under the enrolled server key with a nonce and sequence ledger so a replayed call is refused, answers a
// refused call with its code, keeps the last observed state, and answers each sync with a desired-state DSSE envelope
// signed with its test document key in the mode the test sets: good, wrong signature, rotated out, older, replay,
// off-list, a captured reply or a compact JWS. It is a test image and never part of a release.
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
	"strings"
	"sync"
	"time"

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

func serve(env func(string) string, run func(*http.Server) error) error {
	stand, err := newStandIn(env, time.Now)
	if err != nil {
		return err
	}
	certificate, err := tls.X509KeyPair(decoded(env("BAORI_STANDIN_TLS_CERT")), decoded(env("BAORI_STANDIN_TLS_KEY")))
	if err != nil {
		return fmt.Errorf("the stand-in TLS pair does not load: %w", err)
	}
	server := &http.Server{
		Addr: or(env("BAORI_STANDIN_ADDR"), ":8443"), Handler: stand.routes(), ReadHeaderTimeout: 5 * time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12},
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
	bundles     bundles
	ledger      egret.Ledger
	environment string
	documentFP  string
	connector   *dsse.Key
	reply       []byte
	captured    []byte
	lastCall    []byte
	observed    json.RawMessage
	syncs       int
	replays     int
	now         func() time.Time
}

func newStandIn(env func(string) string, now func() time.Time) (*standIn, error) {
	key, err := egret.ParseKey(env("BAORI_STANDIN_DOCUMENT_KEY"))
	if err != nil {
		return nil, fmt.Errorf("the stand-in document key does not load: %w", err)
	}
	documentFP, _ := egret.Fingerprint(key.Public())
	img := image{
		digest: env("BAORI_STANDIN_IMAGE_DIGEST"), registry: env("BAORI_STANDIN_IMAGE_REGISTRY"),
		payload: env("BAORI_STANDIN_IMAGE_PAYLOAD"), signature: env("BAORI_STANDIN_IMAGE_SIGNATURE"),
	}
	environment := or(env("BAORI_STANDIN_ENVIRONMENT"), "production")
	docs, err := newDocuments(key, environment, img, now)
	if err != nil {
		return nil, fmt.Errorf("the stand-in document signer does not load: %w", err)
	}
	policy, err := policyRef(env, docs.policy)
	if err != nil {
		return nil, err
	}
	docs.policy, docs.releaseDigest = policy, env(envReleaseDigest)
	held := newBundles(env)
	if err := held.load(); err != nil {
		return nil, err
	}
	docs.bundleRef, _ = held.reference()
	return &standIn{
		registry: enrolcode.New(), docs: docs, bundles: held, environment: environment, documentFP: documentFP,
		reply: held.replyBody(""), now: now,
	}, nil
}

func (s *standIn) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /connector/enrol", s.enrol)
	mux.HandleFunc("POST /connector/sync", s.sync)
	mux.HandleFunc("POST /stand-in/codes", s.issue)
	mux.HandleFunc("POST /stand-in/confirm", s.confirm)
	mux.HandleFunc("POST /stand-in/mode", s.mode)
	mux.HandleFunc("POST /stand-in/replay-request", s.replayRequest)
	mux.HandleFunc("GET /stand-in/status", s.status)
	return mux
}

func (s *standIn) enrol(w http.ResponseWriter, r *http.Request) {
	var request egret.EnrolRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, egret.MaxBody)).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{keyCode: "enrol-refused"})
		return
	}
	environment := or(request.Environment, s.environment)
	if err := s.registry.Redeem(environment, request.Code, request.PublicKey, s.now()); err != nil {
		writeJSON(w, http.StatusGone, map[string]string{keyCode: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"document_fingerprint": s.documentFP})
}

// sync verifies the sync-call envelope through egret.VerifySyncCall under the enrolled server key, records it in the
// ledger and answers with the mode's reply. A sync before both fingerprints are confirmed is request-refused; a
// refused envelope is answered with its code and the sentence that says the fix, and changes nothing.
func (s *standIn) sync(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, egret.MaxBody))
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.connectorKey()
	if key == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{keyCode: "request-refused"})
		return
	}
	call, ledger, err := egret.VerifySyncCall(*key, body, s.environment, s.ledger, s.now())
	if err != nil {
		refuse(w, err)
		return
	}
	s.ledger = ledger
	s.observed, _ = json.Marshal(call.Observed)
	s.syncs++
	s.lastCall = body
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(s.reply)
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

func (s *standIn) mode(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Mode     string  `json:"mode"`
		Image    *string `json:"image_digest"`
		Bundles  bool    `json:"bundles"`
		Release  string  `json:"release_bundle"`
		Approval string  `json:"approval_bundle"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, egret.MaxBody)).Decode(&ask)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ask.Image != nil && !s.setImage(*ask.Image) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			keyCode: "bad-image", keySentence: "set image_digest to sha256: and 64 lowercase hex characters, or none",
		})
		return
	}
	if ask.Bundles {
		if err := s.bundles.take(ask.Release, ask.Approval); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{keyCode: "bad-bundle", keySentence: err.Error()})
			return
		}
	}
	if ask.Mode == modeCaptured {
		s.reply = s.captured
		writeJSON(w, http.StatusOK, map[string]string{"mode": ask.Mode})
		return
	}
	config, err := s.setMode(ask.Mode)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{keyCode: "sign-failed", keySentence: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mode": ask.Mode, "config_version": config})
}

// setImage sets the image digest the next documents name: a digest, or none for a release with a source target and
// no image. The caller holds the lock.
func (s *standIn) setImage(value string) bool {
	switch {
	case value == "none":
		s.docs.image.digest = ""
	case validDigest(value):
		s.docs.image.digest = value
	default:
		return false
	}
	return true
}

// setMode reads the bundle files again, so a compose test may write them after the stand-in starts, signs the mode's
// document naming the release bundle by its digest, and makes the reply the stand-in serves from now on. A bad file
// refuses the mode and leaves the current reply. The caller holds the lock.
func (s *standIn) setMode(mode string) (string, error) {
	if err := s.bundles.load(); err != nil {
		return "", err
	}
	s.docs.bundleRef, _ = s.bundles.reference()
	s.docs.heldRelease = s.bundles.payloadDigest()
	token, config, err := s.docs.forMode(mode)
	if err != nil {
		return "", err
	}
	s.reply = s.bundles.replyBody(token)
	if mode == modeGood && s.captured == nil {
		s.captured = s.reply
	}
	return config, nil
}

// replayRequest offers the last accepted sync-call envelope again, as an attacker who captured it would: the ledger
// still holds its nonce, so it is refused with document-replay and counted.
func (s *standIn) replayRequest(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.connectorKey()
	refused := key == nil
	if !refused {
		_, _, err := egret.VerifySyncCall(*key, s.lastCall, s.environment, s.ledger, s.now())
		refused = err != nil
	}
	if refused {
		s.replays++
	}
	writeJSON(w, http.StatusOK, map[string]bool{"refused": refused})
}

func (s *standIn) status(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, enrolled := s.registry.Enrolment(s.environment)
	writeJSON(w, http.StatusOK, map[string]any{
		"syncs": s.syncs, "observed": s.observed, "enrolled": enrolled, "confirmed": pending.Confirmed,
		"replays_refused": s.replays, "server_fingerprint": fingerprintOf(pending.PublicKey),
		"document_fingerprint": s.documentFP,
	})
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
