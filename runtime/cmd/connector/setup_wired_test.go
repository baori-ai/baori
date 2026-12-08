package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/enrolcode"
	"github.com/baori-ai/baori/runtime/internal/egret/setup"
)

// setupKey is the owner's enrolment proof key the wired set-up page takes: 64 lowercase hex characters.
const setupBlock = "5e6f7a8b9c0d1e2f"

const setupKey = setupBlock + setupBlock + setupBlock + setupBlock

// setupDigest is the setting value for setupKey: sha256 of its 64 characters as text.
func setupDigest() string {
	sum := sha256.Sum256([]byte(setupKey))
	return hex.EncodeToString(sum[:])
}

// idleClock is the wired clock for the set-up page: its sleeps last until their context ends, so the waiting line is
// logged once and never on the wall clock.
type idleClock struct{ chainClock }

func (idleClock) Sleep(ctx context.Context, _ time.Duration) error {
	<-ctx.Done()
	return ctx.Err()
}

// setupWiring is the connector wired for real against a stand-in Egret, with the addresses its health endpoint and
// public address listen on.
type setupWiring struct {
	parts  egret.Parts
	health string
	public string
	dir    string
	log    *lockedLog
	egret  *httptest.Server
	code   string
}

func wireSetup(t *testing.T, extra map[string]string) (*setupWiring, error) {
	t.Helper()
	registry := enrolcode.New()
	now := testNow()
	server := egretEnrol(t, registry, func() time.Time { return now })
	values := connectorEnv(t, server, map[string]string{publicAddr: loopbackAddr, builderSetting: builderAddr})
	for name, value := range extra {
		if value == "" {
			delete(values, name)
			continue
		}
		values[name] = value
	}
	log := &lockedLog{w: &notedBuffer{wrote: make(chan struct{}, 1)}}
	s := &setupWiring{
		dir: filepath.Dir(values["BAORI_CONNECTOR_STATE"]), log: log, egret: server,
		code: registry.Issue(stagingEnv, now),
	}
	var bound []string
	listen := func(addr string) (net.Listener, error) {
		listener, err := listenTCP(addr)
		if err == nil {
			t.Cleanup(func() { _ = listener.Close() })
			bound = append(bound, listener.Addr().String())
		}
		return listener, err
	}
	w := wiring{clock: idleClock{}, log: s.log, ctx: t.Context(), listen: listen}
	parts, err := w.wire(egret.Settings{
		Env: envFrom(values), Store: egret.NewFileStore(values["BAORI_CONNECTOR_STATE"]), Address: server.URL,
		Environment: stagingEnv,
	})
	s.parts = parts
	if len(bound) == 2 {
		s.health, s.public = bound[0], bound[1]
	}
	return s, err
}

// notedBuffer is the wired connector's log, which signals each write so a test can wait for a line without polling.
type notedBuffer struct {
	bytes.Buffer
	wrote chan struct{}
}

func (b *notedBuffer) Write(p []byte) (int, error) {
	n, err := b.Buffer.Write(p)
	select {
	case b.wrote <- struct{}{}:
	default:
	}
	return n, err
}

// logged is what the wired connector has logged so far.
func (s *setupWiring) logged() string {
	s.log.mu.Lock()
	defer s.log.mu.Unlock()
	return s.log.w.(*notedBuffer).String()
}

// waitLogged waits until the connector has logged line, so a key pasted after it finds the wait already started: a
// key pasted first is held before the wait begins, and the wait then ends at once without its line.
func (s *setupWiring) waitLogged(t *testing.T, line string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for !strings.Contains(s.logged(), line) {
		select {
		case <-s.log.w.(*notedBuffer).wrote:
		case <-ctx.Done():
			t.Fatalf("the connector never logged %q: %s", line, s.logged())
		}
	}
}

// page asks one address of the wired connector for the set-up page.
func (s *setupWiring) page(t *testing.T, method, addr, body string) (int, string) {
	t.Helper()
	request, _ := http.NewRequestWithContext(t.Context(), method, "http://"+addr+setup.Path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, setup.Path, err)
	}
	defer func() { _ = answer.Body.Close() }()
	raw, _ := io.ReadAll(answer.Body)
	return answer.StatusCode, string(raw)
}

// @obligation AC-10
// @obligation AC-18
// @obligation AC-19
// TestAC10TheWiredSetUpPageTakesTheKeyAndTheConnectorEnrolsWithIt proves the real wiring serves the set-up form on the
// public address and not on the health endpoint, the wired wait ends with the pasted key, the wired enrol request is
// proved with it and accepted by the stand-in Egret, and the held key file is removed and the page closed only once the
// wired enrolled hook runs after the state is saved.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC10TheWiredSetUpPageTakesTheKeyAndTheConnectorEnrolsWithIt(t *testing.T) {
	s, err := wireSetup(t, map[string]string{setup.DigestSetting: setupDigest()})
	if err != nil || s.parts.ProofKey == nil {
		t.Fatalf("the set-up page was not wired: %v", err)
	}
	if status, body := s.page(t, http.MethodGet, s.public, ""); status != http.StatusOK ||
		!strings.Contains(body, `<form class="setup"`) {
		t.Fatalf("the public address did not serve the form: %d", status)
	}
	if status, _ := s.page(t, http.MethodGet, s.health, ""); status != http.StatusNotFound {
		t.Fatalf("the health endpoint served the set-up page: %d", status)
	}
	key := make(chan []byte, 1)
	go func() {
		held, _ := s.parts.ProofKey(t.Context())
		key <- held
	}()
	waiting := "waiting for the enrolment key on " + setup.Path + " at this server's public address"
	s.waitLogged(t, waiting)
	if status, _ := s.page(t, http.MethodPost, s.public, url.Values{"key": {setupKey}}.Encode()); status != http.StatusOK {
		t.Fatalf("the pasted key was not taken: %d", status)
	}
	held := <-key
	if string(held) != setupKey {
		t.Fatalf("the wired wait did not give the pasted key")
	}
	serverKey := cryptojob.FromECDSA(newComposeKey(t), "")
	enrolment, err := egret.NewEnrolmentWithKey(serverKey, s.code, newComposeKey(t).Public())
	if err != nil {
		t.Fatalf("making the enrolment: %v", err)
	}
	request, _ := enrolment.ProvedRequest(held)
	der, _ := base64.StdEncoding.DecodeString(request.PublicKey)
	mac := hmac.New(sha256.New, []byte(setupKey))
	_, _ = mac.Write(der)
	_, _ = mac.Write([]byte("\n" + request.Suite))
	if request.Proof != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("the request is not proved with the pasted key")
	}
	if err := s.parts.Enrol(t.Context(), s.egret.Client(), request); err != nil {
		t.Fatalf("the stand-in Egret refused the enrolment: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "setup-proof-key")); err != nil {
		t.Fatalf("the held key file was removed before the enrolled state was saved: %v", err)
	}
	s.parts.Enrolled()
	if _, err := os.Stat(filepath.Join(s.dir, "setup-proof-key")); !os.IsNotExist(err) {
		t.Fatalf("the held key file was kept after the enrolled state was saved: %v", err)
	}
	if _, body := s.page(t, http.MethodGet, s.public, ""); !strings.Contains(body, setup.CodeClosed) {
		t.Fatalf("the page did not close after enrolment")
	}
	logged := s.logged()
	if !strings.Contains(logged, waiting) || strings.Contains(logged, setupKey[:16]) ||
		strings.Contains(logged, setupDigest()[:16]) {
		t.Fatalf("the waiting line did not name the address, or the log holds the key")
	}
}

// @obligation AC-11
// @obligation AC-13
// @obligation AC-14
// TestAC13TheWiredSetUpPageFollowsItsSettings proves the real wiring has no set-up route and no wait without the
// digest, stops the start for a digest with no public address, a malformed digest or a settings key of another digest,
// closes the page when the settings key matches, and refuses a body over the page limit.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC13TheWiredSetUpPageFollowsItsSettings(t *testing.T) {
	none, err := wireSetup(t, nil)
	if err != nil || none.parts.ProofKey != nil {
		t.Fatalf("no digest still waited: %v", err)
	}
	if status, _ := none.page(t, http.MethodGet, none.public, ""); status != http.StatusNotFound {
		t.Fatalf("no digest still served the set-up route: %d", status)
	}
	for name, extra := range map[string]map[string]string{
		"no public address":  {setup.DigestSetting: setupDigest(), publicAddr: ""},
		"a malformed digest": {setup.DigestSetting: strings.ToUpper(setupDigest())},
		"two keys":           {setup.DigestSetting: setupDigest(), setup.KeySetting: strings.Repeat("0", 64)},
	} {
		if _, err := wireSetup(t, extra); err == nil {
			t.Fatalf("%s did not stop the start", name)
		}
	}
	both, err := wireSetup(t, map[string]string{setup.DigestSetting: setupDigest(), setup.KeySetting: setupKey})
	if err != nil || both.parts.ProofKey != nil {
		t.Fatalf("a matching settings key still waited: %v", err)
	}
	if _, body := both.page(t, http.MethodGet, both.public, ""); !strings.Contains(body, setup.CodeClosed) {
		t.Fatalf("a matching settings key left the page open")
	}
	open, err := wireSetup(t, map[string]string{setup.DigestSetting: setupDigest()})
	if err != nil {
		t.Fatalf("wiring: %v", err)
	}
	big := "key=" + strings.Repeat("a", int(setup.MaxBody))
	if status, body := open.page(t, http.MethodPost, open.public, big); status != http.StatusRequestEntityTooLarge ||
		!strings.Contains(body, "body-too-large") {
		t.Fatalf("a body over the page limit was read: %d", status)
	}
}
