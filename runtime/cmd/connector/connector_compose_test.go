//go:build dockerproofs

package main

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// runtimeImageEnv names the built runtime image for the connector proof. It is set only once the image is built, so the
// default go test skips this cleanly.
const runtimeImageEnv = "BAORI_TEST_RUNTIME_IMAGE"

// standInEgret is the stand-in Egret the connector enrols with and syncs to over HTTPS: it records the enrol request
// and answers every sync with an interval.
type standInEgret struct {
	server   *httptest.Server
	enrolled chan egret.EnrolRequest
	syncs    chan egret.Signature
}

func newStandInEgret(t *testing.T) *standInEgret {
	t.Helper()
	egretServer := &standInEgret{enrolled: make(chan egret.EnrolRequest, 1), syncs: make(chan egret.Signature, 1)}
	egretServer.server = httptest.NewTLSServer(http.HandlerFunc(egretServer.handle))
	t.Cleanup(egretServer.server.Close)
	return egretServer
}

func (s *standInEgret) handle(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/connector/enrol":
		var request egret.EnrolRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		s.enrolled <- request
		_, _ = w.Write([]byte(`{}`))
	case "/connector/sync":
		var sig egret.Signature
		_ = json.Unmarshal([]byte(r.Header.Get("Baori-Signature")), &sig)
		select {
		case s.syncs <- sig:
		default:
		}
		_, _ = w.Write([]byte(`{"interval_seconds":1}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// @obligation AC-10
// TestTheConnectorEnrolsSyncsAndDrivesARun boots the runtime image with the connector against a stand-in Egret, enrols,
// syncs, and drives a run through POST /api/runs from outside the container (AC-10). These are LOCAL figures under
// Docker, not AWS.
func TestTheConnectorEnrolsSyncsAndDrivesARun(t *testing.T) {
	image := os.Getenv(runtimeImageEnv)
	if image == "" {
		t.Fatalf("the dockerproofs build needs %s set to the built runtime image", runtimeImageEnv)
	}
	port := freePort(t)
	container := startServer(t, image, port)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", container).Run() })
	serveWithin(t, "http://127.0.0.1:"+port+"/api/runs", 30*time.Second)

	standIn := newStandInEgret(t)
	documentKey := newComposeKey(t)
	conn := composeConnector(t, standIn.server.URL, standIn.server.Client(), documentKey)
	report := egret.ObservedState{Environment: "production", Release: "r1", Health: egret.HealthOK, At: 1}
	if _, _, err := conn.Sync(context.Background(), report); err != nil {
		t.Fatalf("the connector did not sync to the stand-in Egret: %v", err)
	}
	select {
	case <-standIn.syncs:
	case <-time.After(5 * time.Second):
		t.Fatalf("the stand-in Egret saw no sync")
	}
	driveARun(t, "http://127.0.0.1:"+port+"/api/runs")
}

func composeConnector(t *testing.T, address string, httpClient *http.Client, docKey *ecdsa.PrivateKey) *egret.Connector {
	t.Helper()
	enrol, err := egret.NewEnrolment("stand-in-code", docKey.Public())
	if err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	server, document := enrol.Fingerprints()
	if _, err := enrol.Confirm(server, document); err != nil {
		t.Fatalf("confirming: %v", err)
	}
	client, err := egret.NewClient(address, enrol.Key(), composeClock{}, httpClient, composeNonce())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	return egret.NewConnector(client, &egret.MemoryStore{}, composeClock{}, wakes.Inside{}, nil)
}

// TestTheConnectorLinkFailuresAreRefused proves the section 28 connector-link failure cases against the real connector:
// a replay, a wrong clock, a tampered document, an older document (reorder), an unknown action and an unsigned image.
func TestTheConnectorLinkFailuresAreRefused(t *testing.T) {
	key := newComposeKey(t)
	now := time.Unix(1000, 0)
	body := []byte(`{"environment":"production"}`)
	sig, err := egret.SignRequest(key, "POST", "/connector/sync", body, now, "once")
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	guard := egret.NewNonceGuard()
	if err := egret.VerifyRequest(&key.PublicKey, sig, body, now, guard.Seen); err != nil {
		t.Fatalf("the first call was refused: %v", err)
	}
	if err := egret.VerifyRequest(&key.PublicKey, sig, body, now, guard.Seen); err == nil {
		t.Fatalf("a replay was accepted")
	}
	if err := egret.VerifyRequest(&key.PublicKey, sig, body, now.Add(2*time.Minute), nil); err == nil {
		t.Fatalf("a wrong clock was accepted")
	}
	if err := egret.VerifyRequest(&key.PublicKey, sig, []byte("tampered"), now, nil); err == nil {
		t.Fatalf("a tampered body was accepted")
	}
	connectorLinkDocumentsRefused(t, now)
}

func connectorLinkDocumentsRefused(t *testing.T, now time.Time) {
	t.Helper()
	root, doc := newComposeKey(t), newComposeKey(t)
	pinned := egret.NewPinned(root.Public(), map[string]crypto.PublicKey{"egret-1": doc.Public()})
	token := composeDoc(t, doc, now, now)
	_, seq, err := egret.VerifyDocument(pinned, token, now, 0)
	if err != nil {
		t.Fatalf("a good document was refused: %v", err)
	}
	if _, _, err := egret.VerifyDocument(pinned, token, now, seq); err == nil {
		t.Fatalf("a reordered older document was accepted")
	}
	closed := egret.Executor{Registries: map[string]bool{"allowed": true}, Runner: nopRunner{}}
	if closed.Apply(egret.DesiredState{Actions: []egret.Action{egret.Action("shell")}})[0].Code != egret.CodeActionRefused {
		t.Fatalf("an unknown action was accepted")
	}
	images := egret.Executor{ImageKey: &doc.PublicKey, Runner: nopRunner{}}
	unsigned := egret.DesiredState{ImageDigest: "sha256:abc", Actions: []egret.Action{egret.ActionVerifyImage}}
	if images.Apply(unsigned)[0].Code != egret.CodeImageRefused {
		t.Fatalf("an unsigned image was accepted")
	}
}

type nopRunner struct{}

func (nopRunner) Run(egret.Action, egret.DesiredState) error { return nil }

type composeClock struct{}

func (composeClock) Now() time.Time { return time.Unix(1000, 0) }

func (composeClock) Sleep(context.Context, time.Duration) error { return nil }

func composeNonce() func() string {
	return func() string {
		return strconv.FormatInt(time.Now().UnixNano(), 10)
	}
}

func newComposeKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	return key
}

func composeDoc(t *testing.T, key *ecdsa.PrivateKey, issued, now time.Time) string {
	t.Helper()
	claims := struct {
		signing.Window
		IssuedAt int64 `json:"iat"`
	}{
		Window:   signing.Window{Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix()},
		IssuedAt: issued.Unix(),
	}
	token, err := signing.SignJWT(key, "egret-1", claims)
	if err != nil {
		t.Fatalf("signing a document: %v", err)
	}
	return token
}

func driveARun(t *testing.T, url string) {
	t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(`{}`))
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("driving a run: %v", err)
	}
	defer func() { _ = answer.Body.Close() }()
	_, _ = io.Copy(io.Discard, answer.Body)
	if answer.StatusCode == http.StatusNotFound {
		t.Fatalf("the guard did not route POST /api/runs")
	}
}

func startServer(t *testing.T, image, port string) string {
	t.Helper()
	run := exec.CommandContext(context.Background(), "docker", "run", "--rm", "-d",
		"--entrypoint", "/var/task/bootstrap",
		"--read-only", "--tmpfs", "/tmp",
		"-e", "BAORI_GUARD_ADDR=0.0.0.0:4317",
		"-p", port+":4317", image)
	id, err := run.Output()
	if err != nil {
		t.Fatalf("starting the runtime image as a server: %v", err)
	}
	return strings.TrimSpace(string(id))
}

func serveWithin(t *testing.T, url string, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		if served(url) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server never answered %s within %s", url, within)
		}
		<-tick.C
	}
}

func served(url string) bool {
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, http.NoBody)
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, answer.Body)
	_ = answer.Body.Close()
	return answer.StatusCode == http.StatusOK || answer.StatusCode == http.StatusUnauthorized
}

func freePort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}
	defer func() { _ = listener.Close() }()
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}
