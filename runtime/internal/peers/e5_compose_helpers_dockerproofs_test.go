//go:build dockerproofs

package peers

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
)

func compose(t *testing.T, env []string, args ...string) {
	t.Helper()
	base := []string{"compose", "-p", composeProject, "-f", composeFile}
	cmd := exec.CommandContext(context.Background(), "docker", append(base, args...)...) //nolint:gosec // proof args
	cmd.Dir, cmd.Env = "../../..", append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("docker compose %v: %v\n%s", args, err, out)
	}
}

// rawKey is a throwaway ECDSA P-256 key for what the compose containers read as a PEM file, egret.MarshalKey's input,
// and for the person's own signature on the policy, which keeps the one lock their hardware allows.
func rawKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// deskHTTPS writes what desk's HTTPS front door reads: a throwaway certificate and key for example.com. The
// peers-desk-front container serves them on the compose network under that name, as a deployment's front door does,
// so shop reaches desk at a private compose address its fence lets an agent connection reach. It gives the folder and
// the certificate as PEM, which shop trusts.
func deskHTTPS(t *testing.T) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: deskHost}, DNSNames: []string{deskHost},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true, IsCA: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certificate := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	dir, err := os.MkdirTemp("", "baori-peers-front")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // a throwaway test directory the front container reads
		t.Fatal(err)
	}
	files := map[string]string{
		"cert.pem": certificate,
		"key.pem":  string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: private})),
	}
	for name, value := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o644); err != nil { //nolint:gosec // test key
			t.Fatal(err)
		}
	}
	return dir, certificate
}

// shopStep is how the one tool step of a shop run ended: its status, its output and its error.
type shopStep struct {
	Status string         `json:"status"`
	Output map[string]any `json:"output"`
	Error  string         `json:"error"`
}

// ask starts one of shop's agents through shop's own front door and gives its run's id and its tool step. The step is
// what calls desk: shop's guard signs the call, so neither the test nor shop's worker holds a key. An entry whose run
// has not finished within its wait answers 202 with a follow link, so ask follows the run's status until it ends.
func ask(t *testing.T, agent, key string) (string, shopStep) {
	t.Helper()
	request := shopRequest(t, http.MethodPost, "/"+agent, []byte(`{}`))
	request.Header.Set(door.IdempotencyKey, key)
	request.Header.Set("Prefer", "wait=25")
	var answer struct {
		RunID  string `json:"runId"`
		Follow struct {
			Status string `json:"status"`
		} `json:"follow"`
	}
	shopJSON(t, request, &answer, http.StatusAccepted)
	follow := answer.Follow.Status
	if follow == "" {
		follow = entrywait.Follow(answer.RunID).Status
	}
	var detail struct {
		Run struct {
			Status string `json:"status"`
		} `json:"run"`
		Steps []shopStep `json:"steps"`
	}
	deadline := time.After(2 * time.Minute)
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		shopJSON(t, shopRequest(t, http.MethodGet, follow, nil), &detail)
		if entrywait.Finished(detail.Run.Status) {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("the %s run %s had not ended after two minutes: %s", agent, answer.RunID, detail.Run.Status)
		case <-tick.C:
		}
	}
	if len(detail.Steps) != 1 {
		t.Fatalf("the %s run has steps %+v", agent, detail.Steps)
	}
	return answer.RunID, detail.Steps[0]
}

func shopRequest(t *testing.T, method, path string, body []byte) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), method, shopAddress+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+starterKey)
	request.Header.Set("Content-Type", "application/json")
	return request
}

// shopJSON sends one request to shop and reads its JSON answer, which must be 200 or one of the also statuses.
func shopJSON(t *testing.T, request *http.Request, into any, also ...int) {
	t.Helper()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	if (response.StatusCode != http.StatusOK && !slices.Contains(also, response.StatusCode)) ||
		json.Unmarshal(body, into) != nil {
		t.Fatalf("shop answered %s with %d %s", request.URL.Path, response.StatusCode, body)
	}
}
