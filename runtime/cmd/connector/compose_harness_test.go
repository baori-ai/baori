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
	"github.com/baori-ai/baori/runtime/internal/keys"
)

// The compose project the proof runs under, the published addresses, and the images it builds.
const (
	project     = "baori-connector-proof"
	standInURL  = "https://127.0.0.1:8443"
	runtimeURL  = "http://127.0.0.1:4318"
	waitWithin  = 3 * time.Minute
	registryRef = "registry.example.test/acme/agent"
)

// images names each image the proof builds by the variable that overrides its tag, with its default tag and Dockerfile.
func images() map[string][2]string {
	return map[string][2]string{
		"BAORI_TEST_RUNTIME_IMAGE":   {"baori-runtime", "docker/runtime/Dockerfile"},
		"BAORI_TEST_CONNECTOR_IMAGE": {"baori-connector", "docker/runtime/connector.Dockerfile"},
		"BAORI_TEST_EGRET_IMAGE":     {"baori-stand-in-egret", "docker/runtime/standin-egret.Dockerfile"},
	}
}

// proof is the one compose bring-up every test shares: the environment compose reads, the client that trusts the
// stand-in's certificate, and the guard key.
type proof struct {
	root      string
	secretDir string
	env       []string
	client    *http.Client
	key       string
	err       error
}

// shared is the one compose bring-up every proof in this package uses, torn down once in TestMain.
var shared = struct { //nolint:gochecknoglobals // one compose bring-up the five proofs share
	proof
	once sync.Once
}{}

func TestMain(m *testing.M) {
	code := m.Run()
	if shared.root != "" {
		_ = shared.compose("down", "-v", "--remove-orphans")
	}
	os.Exit(code)
}

// ready brings the connector profile up once: images built, the stand-in and runtime healthy, the connector enrolled
// with a fresh code, both fingerprints confirmed, and the first good document applied. It skips cleanly with no Docker.
func ready(t *testing.T) *proof {
	t.Helper()
	if exec.CommandContext(context.Background(), "docker", "info").Run() != nil {
		t.Fatal("the connector compose proof needs Docker")
	}
	shared.once.Do(func() { shared.err = shared.bringUp() })
	if shared.err != nil {
		t.Fatalf("the connector profile did not come up: %v", shared.err)
	}
	return &shared.proof
}

func (p *proof) bringUp() error {
	wd, _ := os.Getwd()
	p.root = filepath.Join(wd, "..", "..", "..")
	if err := p.prepare(); err != nil {
		return err
	}
	if os.Getenv("BAORI_TEST_SKIP_BUILD") == "" {
		for name, image := range images() {
			if err := p.run("docker", "build", "-q", "-f", image[1], "-t", p.lookup(name), "."); err != nil {
				return fmt.Errorf("building %s: %w", image[0], err)
			}
		}
	}
	_ = p.compose("down", "-v", "--remove-orphans")
	if err := p.compose("up", "-d", "--wait", "stand-in-egret", "connector-runtime"); err != nil {
		return err
	}
	var issued map[string]string
	if err := p.call(http.MethodPost, standInURL+"/stand-in/codes", nil, &issued); err != nil {
		return err
	}
	if err := p.secret("enrol_code", issued["code"]); err != nil {
		return err
	}
	if err := p.compose("up", "-d", "--wait", "connector"); err != nil {
		return err
	}
	return p.confirm()
}

// confirm reads the two fingerprints the connector printed, checks them against the ones the stand-in computed, as a
// person reading both screens would, confirms on the stand-in, and restarts the connector with the confirmed values.
func (p *proof) confirm() error {
	status, err := p.until(func(s map[string]any) bool { return s["enrolled"] == true })
	if err != nil {
		return err
	}
	logs, _ := p.output("docker", "compose", "-p", project, "-f", "docker/compose.yaml", "logs", "connector")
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

// prepare makes the TLS pair, the guard keys and the environment compose runs with, and the test's client. The client
// keeps no connection alive: Docker's port forwarder may drop an idle pooled connection without a word, and a request
// sent on it hangs until the client timeout.
func (p *proof) prepare() error {
	certPEM, keyPEM, err := selfSigned()
	if err != nil {
		return err
	}
	document, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	documentKey, _ := egret.MarshalKey(document)
	documentDER, _ := x509.MarshalPKIXPublicKey(document.Public())
	fixture := func(name string) string {
		data, _ := fs.ReadFile(os.DirFS(filepath.Join(p.root, "runtime", "internal", "imagesig", "testdata")), name)
		return strings.TrimSpace(string(data))
	}
	keysDir, err := p.guardKeys()
	if err != nil {
		return err
	}
	if err := p.secrets(map[string]string{
		"enrol_code": "unset", "egret_document_key": base64.StdEncoding.EncodeToString(documentDER),
		"image_key": fixture("cosign.pub"), "guard_api_key": p.key,
	}); err != nil {
		return err
	}
	p.env = append(os.Environ(), "BAORI_SECRETS_DIR="+p.secretDir,
		"BAORI_TEST_STANDIN_TLS_CERT="+base64.StdEncoding.EncodeToString(certPEM),
		"BAORI_TEST_STANDIN_TLS_KEY="+base64.StdEncoding.EncodeToString(keyPEM),
		"BAORI_TEST_EGRET_CA="+base64.StdEncoding.EncodeToString(certPEM),
		"BAORI_TEST_STANDIN_DOCUMENT_KEY="+documentKey,
		"BAORI_TEST_IMAGE_DIGEST="+fixture("digest"), "BAORI_TEST_IMAGE_REGISTRY="+registryRef,
		"BAORI_TEST_IMAGE_PAYLOAD="+base64.StdEncoding.EncodeToString([]byte(fixture("payload.json"))),
		"BAORI_TEST_IMAGE_SIGNATURE="+fixture("payload.sig"),
		"BAORI_TEST_GUARD_KEYS_DIR="+keysDir,
	)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(certPEM)
	p.client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DisableKeepAlives: true,
	}}
	return nil
}

// guardKeys makes the guard key the test and the connector call the guard with, and the keys directory holding its
// hash that compose mounts into the runtime.
func (p *proof) guardKeys() (string, error) {
	dir, err := os.MkdirTemp("", "baori-keys")
	if err != nil {
		return "", err
	}
	p.key = fmt.Sprintf("proof-%d", time.Now().UnixNano())
	keysJSON := fmt.Sprintf(`{"keys":[{"name":"proof","hash":%q,"permissions":["operator"]}]}`, keys.Hash(p.key))
	return dir, readable(dir, "keys.json", keysJSON)
}

// secrets writes the test secret files the connector reads through their _FILE form into a fresh directory.
func (p *proof) secrets(values map[string]string) error {
	dir, err := os.MkdirTemp("", "baori-secrets")
	if err != nil {
		return err
	}
	p.secretDir = dir
	for name, value := range values {
		if err := p.secret(name, value); err != nil {
			return err
		}
	}
	return nil
}

func (p *proof) secret(name, value string) error {
	return readable(p.secretDir, name, value)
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

// call sends one request and reads its JSON answer. A read or a mode switch that met a transport error, never an
// answer, is tried once more, since sending it twice gives the same result; starting a run or issuing a code is not.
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

// send makes one request, with the guard key when it goes to the runtime.
func (p *proof) send(method, url string, body any) (*http.Response, error) {
	data, _ := json.Marshal(body)
	request, _ := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	if strings.HasPrefix(url, runtimeURL) {
		request.Header.Set("Authorization", "Bearer "+p.key)
	}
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

func (p *proof) mode(t *testing.T, mode string) {
	t.Helper()
	if err := p.call(http.MethodPost, standInURL+"/stand-in/mode", map[string]string{"mode": mode}, nil); err != nil {
		t.Fatalf("setting the stand-in to %s: %v", mode, err)
	}
}

// applied makes sure a good document is applied and gives the observed state with its config version.
func (p *proof) applied(t *testing.T) egret.ObservedState {
	t.Helper()
	var answer map[string]string
	err := p.call(http.MethodPost, standInURL+"/stand-in/mode", map[string]string{"mode": "good"}, &answer)
	if err != nil {
		t.Fatalf("asking for a good document: %v", err)
	}
	return p.observed(t, func(o egret.ObservedState) bool { return o.ConfigVersion == answer["config_version"] })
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
