//go:build dockerproofs

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

// The compose project the proofs run under, the published addresses, how long a bounded wait lasts, and the https
// origin the connector's passkeys are made for. The public listener is plain HTTP on the host's loopback (a TLS front
// would stand before it); the origin is only compared, so the software passkey names it while the test calls 8444.
const (
	project         = "baori-connector-proof"
	standInURL      = "https://127.0.0.1:8443"
	publicURL       = "http://127.0.0.1:8444"
	waitWithin      = 3 * time.Minute
	connectorOrigin = "https://localhost:8444"
	peersAgentKey   = "connector-proof-agent-key-not-a-secret"
)

// images names each image the proofs build by the variable that overrides its tag, with its default tag and Dockerfile.
func images() map[string][2]string {
	return map[string][2]string{
		"BAORI_TEST_RUNTIME_IMAGE":   {"baori-runtime", "docker/runtime/Dockerfile"},
		"BAORI_TEST_CONNECTOR_IMAGE": {"baori-connector", "docker/runtime/connector.Dockerfile"},
		"BAORI_TEST_EGRET_IMAGE":     {"baori-stand-in-egret", "docker/runtime/standin-egret.Dockerfile"},
	}
}

// proof is one compose bring-up of the connector profile: the environment compose reads, the client that trusts the
// stand-in's certificate, and the guard key.
type proof struct {
	root      string
	secretDir string
	env       []string
	client    *http.Client
	key       string
}

// built makes the three images once for every scenario of the package.
var built = struct { //nolint:gochecknoglobals // the images are built once for both scenarios
	once sync.Once
	err  error
}{}

// lastRoot is the repository root of the last bring-up, so TestMain takes the profile down even after a failure.
var lastRoot string //nolint:gochecknoglobals // the teardown TestMain does once

func TestMain(m *testing.M) {
	code := m.Run()
	if lastRoot != "" {
		down := exec.CommandContext(context.Background(), "docker", "compose", "-p", project, "-f",
			"docker/compose.yaml", "--profile", "connector", "down", "-v", "--remove-orphans")
		down.Dir = lastRoot
		_ = down.Run()
	}
	os.Exit(code)
}

// bringUp starts the connector profile from nothing for one scenario (NFR-5: one at a time, `down -v` before and
// after): the images built once, the stand-in Egret and the runtime healthy, the connector installed with the first
// trust policy in the environment named, enrolled with a fresh code and both fingerprints confirmed. The engine's
// socket is mounted, so the release gate reads the /var/task layout of the agent image. Every wait is bounded.
func bringUp(t *testing.T, environment string, first chain.Signed) *proof {
	t.Helper()
	if exec.CommandContext(t.Context(), "docker", "info").Run() != nil {
		t.Fatal("the connector compose proof needs Docker")
	}
	p := &proof{}
	wd, _ := os.Getwd()
	p.root = filepath.Join(wd, "..", "..", "..")
	lastRoot = p.root
	if err := p.prepare(); err != nil {
		t.Fatalf("preparing the compose settings: %v", err)
	}
	built.once.Do(func() { built.err = p.buildImages() })
	if built.err != nil {
		t.Fatalf("building the images: %v", built.err)
	}
	_ = p.compose("down", "-v", "--remove-orphans")
	t.Cleanup(func() { _ = p.compose("down", "-v", "--remove-orphans") })
	p.env = append(p.env, p.withPolicy(t, first)...)
	p.env = append(p.env, p.withEngine(t, environment)...)
	if err := p.compose("up", "-d", "--wait", "stand-in-egret", "connector-runtime"); err != nil {
		t.Fatalf("starting the stand-in and the runtime: %v", err)
	}
	var issued map[string]string
	if err := p.call(http.MethodPost, standInURL+"/stand-in/codes", nil, &issued); err != nil {
		t.Fatalf("issuing an enrolment code: %v", err)
	}
	if err := readable(p.secretDir, "enrol_code", issued["code"]); err != nil {
		t.Fatal(err)
	}
	if err := p.compose("up", "-d", "--wait", "connector"); err != nil {
		t.Fatalf("starting the connector: %v\n%s", err, p.logs())
	}
	if err := p.confirm(); err != nil {
		t.Fatalf("confirming the connector: %v\n%s", err, p.logs())
	}
	return p
}

func (p *proof) buildImages() error {
	if os.Getenv("BAORI_TEST_SKIP_BUILD") != "" {
		return nil
	}
	for name, image := range images() {
		if err := p.run("docker", "build", "-q", "-f", image[1], "-t", p.lookup(name), "."); err != nil {
			return fmt.Errorf("building %s: %w", image[0], err)
		}
	}
	return nil
}

// withPolicy writes the first trust policy where the connector's install reads it, as the install command does.
func (p *proof) withPolicy(t *testing.T, first chain.Signed) []string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string][]byte{"policy.json": first.Payload, "policy.sigstore.json": first.Bundle} {
		if err := readable(dir, name, string(data)); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	return []string{
		"BAORI_TEST_CHAIN_DIR=" + dir,
		"BAORI_TEST_TRUST_POLICY_FILE=/run/chain/policy.json",
		"BAORI_TEST_TRUST_POLICY_BUNDLE_FILE=/run/chain/policy.sigstore.json",
		"BAORI_TEST_CONNECTOR_ORIGIN=" + connectorOrigin,
	}
}

// withEngine is the compose settings of a connector and stand-in in environment, with the engine's socket mounted
// into the connector and its group added.
func (p *proof) withEngine(t *testing.T, environment string) []string {
	t.Helper()
	group, err := p.output("docker", "run", "--rm", "--entrypoint", "/bin/sh", "-v", "/var/run/docker.sock:/s",
		p.lookup("BAORI_TEST_RUNTIME_IMAGE"), "-c", "stat -c %g /s")
	if err != nil {
		t.Fatalf("reading the group of the engine socket: %v: %s", err, group)
	}
	return []string{
		"BAORI_TEST_CONNECTOR_ENVIRONMENT=" + environment,
		"BAORI_TEST_CONNECTOR_DOCKER_SOCKET=/var/run/docker.sock",
		"BAORI_TEST_CONNECTOR_DOCKER_GROUP=" + strings.TrimSpace(group),
	}
}

// confirm reads the two fingerprints the connector printed, checks them against the ones the stand-in computed, as a
// person reading both screens would, confirms on the stand-in, and restarts the connector with the confirmed values.
func (p *proof) confirm() error {
	status, err := p.until(func(s map[string]any) bool { return s["enrolled"] == true })
	if err != nil {
		return err
	}
	logs := p.logs()
	server, document := fmt.Sprint(status["server_fingerprint"]), fmt.Sprint(status["document_fingerprint"])
	if !strings.Contains(logs, "server fingerprint "+server) || !strings.Contains(logs, "document fingerprint "+document) {
		return fmt.Errorf("the connector's fingerprints do not match the stand-in's: %s", logs)
	}
	body := map[string]string{"server_fingerprint": server, "document_fingerprint": document}
	if err := p.call(http.MethodPost, standInURL+"/stand-in/confirm", body, nil); err != nil {
		return err
	}
	p.env = append(p.env, "BAORI_EXPECT_SERVER_FINGERPRINT="+server, "BAORI_EXPECT_DOCUMENT_FINGERPRINT="+document)
	return p.compose("up", "-d", "--wait", "connector")
}

// logs is what the connector printed.
func (p *proof) logs() string {
	out, _ := p.output("docker", "compose", "-p", project, "-f", "docker/compose.yaml", "logs", "connector")
	return out
}

// prepare makes the TLS pair, the guard key, the secrets and the environment compose runs with, and the test's
// client. The client keeps no connection alive: Docker's port forwarder may drop an idle pooled connection without a
// word, and a request sent on it hangs until the client timeout.
func (p *proof) prepare() error {
	certPEM, keyPEM, err := selfSigned()
	if err != nil {
		return err
	}
	document, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	documentKey, _ := egret.MarshalKey(document)
	documentDER, _ := x509.MarshalPKIXPublicKey(document.Public())
	imageKey, _ := fs.ReadFile(os.DirFS(filepath.Join(p.root, "runtime", "internal", "imagesig", "testdata")),
		"cosign.pub")
	keysDir, err := p.guardKeys()
	if err != nil {
		return err
	}
	if err := p.secrets(map[string]string{
		"enrol_code": "unset", "egret_document_key": base64.StdEncoding.EncodeToString(documentDER),
		"image_key": strings.TrimSpace(string(imageKey)), "guard_api_key": p.key,
	}); err != nil {
		return err
	}
	p.env = append(os.Environ(), "BAORI_SECRETS_DIR="+p.secretDir,
		"BAORI_TEST_STANDIN_TLS_CERT="+base64.StdEncoding.EncodeToString(certPEM),
		"BAORI_TEST_STANDIN_TLS_KEY="+base64.StdEncoding.EncodeToString(keyPEM),
		"BAORI_TEST_EGRET_CA="+base64.StdEncoding.EncodeToString(certPEM),
		"BAORI_TEST_STANDIN_DOCUMENT_KEY="+documentKey,
		"BAORI_TEST_GUARD_KEYS_DIR="+keysDir,
		"BAORI_TEST_PEERS_AGENT_KEY="+peersAgentKey,
	)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(certPEM)
	p.client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DisableKeepAlives: true,
	}}
	return nil
}

// guardKeys makes the guard key the connector calls the guard with, and the keys directory holding its hash that
// compose mounts into the runtime, with the guard's signing key for calls between agents, which a guard reading the
// policy feed needs to start.
func (p *proof) guardKeys() (string, error) {
	dir, err := os.MkdirTemp("", "baori-keys")
	if err != nil {
		return "", err
	}
	p.key = fmt.Sprintf("proof-%d", time.Now().UnixNano())
	keysJSON := fmt.Sprintf(`{"keys":[{"name":"proof","hash":%q,"permissions":["operator"]}]}`, keys.Hash(p.key))
	if err := readable(dir, "keys.json", keysJSON); err != nil {
		return "", err
	}
	signer, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	encoded, _ := egret.MarshalKey(signer)
	return dir, readable(dir, "peers-signer", encoded)
}

// secrets writes the test secret files the connector reads through their _FILE form into a fresh directory.
func (p *proof) secrets(values map[string]string) error {
	dir, err := os.MkdirTemp("", "baori-secrets")
	if err != nil {
		return err
	}
	p.secretDir = dir
	for name, value := range values {
		if err := readable(p.secretDir, name, value); err != nil {
			return err
		}
	}
	return nil
}

// readable writes a test file the non-root container users can read: the directory and the file are world-readable,
// which only these throwaway test values may be.
func readable(dir, name, value string) error {
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // a throwaway test directory the containers read
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), []byte(value), 0o644) //nolint:gosec // a throwaway test value
}

func (p *proof) lookup(name string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return images()[name][0]
}

func (p *proof) compose(args ...string) error {
	base := []string{"compose", "-p", project, "-f", "docker/compose.yaml", "--profile", "connector"}
	return p.run("docker", append(base, args...)...)
}

func (p *proof) run(name string, args ...string) error {
	out, err := p.output(name, args...)
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, out)
	}
	return nil
}

func (p *proof) output(name string, args ...string) (string, error) {
	cmd := exec.CommandContext(context.Background(), name, args...) //nolint:gosec // docker with the proof's own args
	cmd.Dir, cmd.Env = p.root, p.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// call sends one request to the stand-in and reads its JSON answer. A read or a mode switch that met a transport
// error, never an answer, is tried once more, since sending it twice gives the same result; issuing a code is not.
func (p *proof) call(method, url string, body, into any) error {
	answer, err := p.send(method, url, body)
	if err != nil && (method == http.MethodGet || strings.HasSuffix(url, "/stand-in/mode")) {
		answer, err = p.send(method, url, body)
	}
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(answer.Body, 1<<20))
	if answer.StatusCode >= 300 {
		return fmt.Errorf("%s %s answered %d: %s", method, url, answer.StatusCode, raw)
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(raw, into)
}

func (p *proof) send(method, url string, body any) (*http.Response, error) {
	data, _ := json.Marshal(body)
	request, _ := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	return p.client.Do(request)
}

// until polls the stand-in's status with a bounded deadline until the condition holds; no fixed sleep is used.
func (p *proof) until(holds func(map[string]any) bool) (map[string]any, error) {
	deadline := time.Now().Add(waitWithin)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var status map[string]any
	for time.Now().Before(deadline) {
		if p.call(http.MethodGet, standInURL+"/stand-in/status", nil, &status) == nil && holds(status) {
			return status, nil
		}
		<-tick.C
	}
	return status, fmt.Errorf("the stand-in never reached the condition: %v", status)
}

// observed waits for an observed state the connector reported that satisfies the condition.
func (p *proof) observed(t *testing.T, holds func(egret.ObservedState) bool) egret.ObservedState {
	t.Helper()
	var state egret.ObservedState
	_, err := p.until(func(s map[string]any) bool {
		raw, _ := json.Marshal(s["observed"])
		return json.Unmarshal(raw, &state) == nil && holds(state)
	})
	if err != nil {
		t.Fatalf("no observed state held: %v (last %+v)", err, state)
	}
	return state
}

// mode sets the reply the stand-in serves: its Egret statement and key rotation only.
func (p *proof) mode(t *testing.T, mode string) {
	t.Helper()
	if err := p.call(http.MethodPost, standInURL+"/stand-in/mode", map[string]string{"mode": mode}, nil); err != nil {
		t.Fatalf("setting the stand-in to %s: %v", mode, err)
	}
}

func selfSigned() ([]byte, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "stand-in-egret"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		DNSNames: []string{"stand-in-egret", "localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, _ := x509.MarshalPKCS8PrivateKey(key)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}
