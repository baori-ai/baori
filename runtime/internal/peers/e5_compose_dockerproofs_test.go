//go:build dockerproofs

package peers

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

const (
	composeProject = "baori-peers-proof"
	composeFile    = "docker/compose.peers.yaml"
	composeEntry   = "refund"
	shopAddress    = "http://127.0.0.1:4331"
	deskHost       = "example.com"
	deskOrigin     = "https://" + deskHost + ":4333"
	composeAgent   = "peers-compose-agent-key-not-a-secret"
	starterKey     = "peers-compose-starter-key-not-a-secret"
)

// shopProject is what shop's guard reads besides its keys: an agent connection to desk naming the listed refund entry
// and the unlisted cancel entry, their compiled tools, a plan that calls each, and an entry that starts each plan.
func shopProject() map[string]string {
	connection := `{"format":1,"connections":{"desk":{"driver":"agent","settings":{"entries":["cancel","refund"],` +
		`"environment":"` + calleeEnv + `","url":"` + deskOrigin + `"},"env":[],"hosts":["example.com"]}}}`
	return map[string]string{
		"connections.json": connection,
		"tools.json": `{"format":1,"tools":{"desk/cancel":` + agentTool("cancel") + `,"desk/refund":` +
			agentTool("refund") + `}}`,
		"plans/ask-refund.json": askPlan("ask-refund", "refund"),
		"plans/ask-cancel.json": askPlan("ask-cancel", "cancel"),
		"entries.json":          `{"entries":1,"routes":[` + askRoute("ask-refund") + `,` + askRoute("ask-cancel") + `]}`,
	}
}

func agentTool(entry string) string {
	return `{"connection":"desk","source":"openapi","access":"write","description":"Calls ` + entry + `.",` +
		`"input":{"type":"object"},"output":{"type":"object"},"hash":"sha256:` +
		"0000000000000000000000000000000000000000000000000000000000000000" + `","method":"POST","path":"/peers/` +
		entry + `"}`
}

func askPlan(agent, entry string) string {
	return `{"plan":1,"agent":"` + agent + `","version":"1.0.0","input":{},"connections":["desk:write"],"steps":[` +
		`{"id":"call","kind":"tool","tool":"desk/` + entry + `","access":"write","connection":"desk",` +
		`"hosts":["example.com"]}]}`
}

func askRoute(agent string) string {
	return `{"kind":"http","address":"/` + agent + `","agent":"` + agent + `","file":"entries/agents.ts",` +
		`"auth":{"kind":"api-key"},"public":false}`
}

// runtimeFolder writes what one runtime container reads: keys.json, the kept list, its signing key and any other
// file, world-readable for the non-root container user, as only throwaway test values may be.
func runtimeFolder(t *testing.T, key *ecdsa.PrivateKey, keysJSON string, more map[string]string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "baori-peers")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	signer, err := egret.MarshalKey(key)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"keys.json": keysJSON, "signer": signer}
	for name, value := range more {
		files[name] = value
	}
	for name, value := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // a throwaway test directory
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o644); err != nil { //nolint:gosec // test value
			t.Fatal(err)
		}
	}
	if err := filepath.Walk(dir, func(path string, info os.FileInfo, _ error) error {
		if info != nil && info.IsDir() {
			return os.Chmod(path, 0o755) //nolint:gosec // a throwaway test directory the containers read
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func keyLine(name, value, permission string) string {
	return `{"name":"` + name + `","hash":"` + keys.Hash(value) + `","permissions":["` + permission + `"]}`
}

// composeFeed writes the policy feed both runtimes read: a trust policy signed by a person's key whose calls let shop
// call desk's refund entry under shop's key and name desk's key for its replies, mode 0600 for the container user.
func composeFeed(t *testing.T, dir string, shop, desk *ecdsa.PrivateKey) {
	t.Helper()
	person := newKey(t)
	spkiOf := func(key *ecdsa.PrivateKey) string {
		der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
		return base64.StdEncoding.EncodeToString(der)
	}
	der, _ := x509.MarshalPKIXPublicKey(&person.PublicKey)
	keyID := chain.DigestOf(der)
	people := []byte(`{"contract_version":"1","environment":"shop-production","issued_at":"2026-11-26T09:00:00Z",` +
		`"people":[],"project":"P-01M8A2B3C4D5E6F7G8H9J0K1M2"}`)
	reach := contract.TrustPolicyEnvironmentsValueReach{
		PeopleDocument: contract.Digest(chain.DigestOf(people)), Domains: []string{},
		Systems: []contract.TrustPolicyEnvironmentsValueReachSystemsItem{},
	}
	now := time.Now().UTC().Truncate(time.Second)
	policy := contract.TrustPolicy{
		DocType: "baori.trust-policy", SchemaVersion: "1.0.0", Project: "P-01M8A2B3C4D5E6F7G8H9J0K1M2", Sequence: 1,
		CreatedAt: contract.UtcTime(now.Format(time.RFC3339)), SignersRequired: 1, ReleasesFrom: "both",
		ExpiresAt: contract.UtcTime(now.AddDate(0, 6, 0).Format(time.RFC3339)), CIIdentities: []contract.TrustPolicyCIIdentitiesItem{},
		Production: contract.TrustPolicyProduction{ApprovalExpiresAfterDays: 7, MinPresenceKeys: 1},
		Keys: []contract.TrustPolicyKeysItem{{
			AddedAt: contract.UtcTime(now.Format(time.RFC3339)), Algorithm: "ecdsa-p256-sha256", KeyID: contract.Digest(keyID),
			Label: "Laptop", Person: "01J8A2B3C4D5E6F7G8H9J0K1M2", Presence: true, PublicKey: base64.StdEncoding.EncodeToString(der),
			Scope: []string{chain.ScopeStrict, chain.ScopeTest}, Store: "secure-enclave",
		}},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{
			callerEnv: {Rules: "strict", MaxRunsPerDay: 1000, Reach: reach},
			calleeEnv: {Rules: "strict", MaxRunsPerDay: 1000, Reach: reach},
		},
		Calls: []contract.TrustPolicyCallsItem{
			{CallerEnvironment: callerEnv, CalleeEnvironment: calleeEnv, Entries: []string{composeEntry}, CallerKey: spkiOf(shop)},
			{CallerEnvironment: calleeEnv, CalleeEnvironment: callerEnv, Entries: []string{}, CallerKey: spkiOf(desk)},
		},
	}
	payload, _ := json.Marshal(policy)
	sum := sha256.Sum256(dsse.PAE(string(dsse.PayloadTypeTrustPolicy), payload))
	sig, _ := ecdsa.SignASN1(rand.Reader, person, sum[:])
	bundle, _ := json.Marshal(map[string]any{
		"mediaType": dsse.BundleMediaType, "dsseEnvelope": dsse.Envelope{
			PayloadType: string(dsse.PayloadTypeTrustPolicy), Payload: base64.StdEncoding.EncodeToString(payload),
			Signatures: []dsse.Signature{{KeyID: keyID, Sig: base64.StdEncoding.EncodeToString(sig)}},
		},
	})
	feed := policyfeed.Feed{
		Version: policyfeed.Version, PolicyDigest: chain.DigestOf(payload), PolicySequence: 1, FeedSequence: 1,
		WrittenAt: now.Add(-time.Minute), PolicyBundle: bundle,
	}
	if err := policyfeed.Write(filepath.Join(dir, "policy-feed.json"), feed); err != nil {
		t.Fatal(err)
	}
}

func compose(t *testing.T, env []string, args ...string) {
	t.Helper()
	base := []string{"compose", "-p", composeProject, "-f", composeFile}
	cmd := exec.CommandContext(context.Background(), "docker", append(base, args...)...) //nolint:gosec // proof args
	cmd.Dir, cmd.Env = "../../..", append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("docker compose %v: %v\n%s", args, err, out)
	}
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

// @obligation AC-99
// @obligation AC-94
// @obligation AC-93
// TestComposeCallsBetweenAgentsWithEgretStopped runs two runtime containers each reading the policy feed the
// connector writes, whose person-signed calls name each runtime's key, and no Egret running. Shop's agent calls desk through shop's own guard: the guard signs
// the call with shop's key, checks the list, sends it over HTTPS to desk's front door and verifies desk's signed
// reply, so the listed call completes the run. A call to an entry the list does not give shop is refused by shop's
// guard before it leaves, and after desk restarts with Egret still stopped the listed call lands again.
func TestComposeCallsBetweenAgentsWithEgretStopped(t *testing.T) {
	if exec.CommandContext(context.Background(), "docker", "info").Run() != nil {
		t.Fatal("the calls between agents compose proof needs Docker")
	}
	shopKey, deskKey := newKey(t), newKey(t)
	frontDir, deskRoot := deskHTTPS(t)
	shopFiles := map[string]string{"roots.pem": deskRoot}
	for name, value := range shopProject() {
		shopFiles[name] = value
	}
	starters := `{"keys":[` + keyLine("starter", starterKey, `ask-refund:run","ask-cancel:run`) + `]}`
	deskKeys := `{"keys":[` + keyLine(door.AgentPrefix+"peers", composeAgent, composeEntry+":run") + `]}`
	shopDir, deskDir := runtimeFolder(t, shopKey, starters, shopFiles), runtimeFolder(t, deskKey, deskKeys, nil)
	composeFeed(t, shopDir, shopKey, deskKey)
	composeFeed(t, deskDir, shopKey, deskKey)
	env := []string{
		"BAORI_TEST_PEERS_AGENT_KEY=" + composeAgent, "BAORI_TEST_PEERS_SHOP_DIR=" + shopDir,
		"BAORI_TEST_PEERS_DESK_DIR=" + deskDir, "BAORI_TEST_UID=" + strconv.Itoa(os.Getuid()),
		"BAORI_TEST_GID=" + strconv.Itoa(os.Getgid()), "BAORI_TEST_PEERS_FRONT_DIR=" + frontDir,
	}
	t.Cleanup(func() { compose(t, env, "down", "-v", "--remove-orphans") })
	compose(t, env, "down", "-v", "--remove-orphans")
	compose(t, env, "up", "-d", "--wait", "peers-shop", "peers-desk", "peers-desk-front")
	listed := func(key string) {
		t.Helper()
		shopRun, step := ask(t, "ask-refund", key)
		deskRun, _ := step.Output["runId"].(string)
		if step.Status != "done" || deskRun == "" || deskRun == shopRun {
			t.Fatalf("the listed call from shop's guard ended %+v", step)
		}
	}
	listed("order-A-1")
	if _, step := ask(t, "ask-cancel", "order-A-2"); step.Status != "failed" ||
		!strings.Contains(step.Error, "does not let this runtime call") {
		t.Fatalf("a call shop is not listed for ended %+v", step)
	}
	compose(t, env, "restart", "peers-desk")
	compose(t, env, "up", "-d", "--wait", "peers-desk")
	listed("order-A-3")
}
