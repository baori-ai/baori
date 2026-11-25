//go:build dockerproofs

package peers

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

const (
	composeProject = "baori-peers-proof"
	composeFile    = "docker/compose.peers.yaml"
	composeEntry   = "refund"
	shopAddress    = "http://127.0.0.1:4331"
	deskAddress    = "http://127.0.0.1:4332"
	deskFront      = "0.0.0.0:4333"
	deskOrigin     = "https://example.com:4333"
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
func runtimeFolder(t *testing.T, key *ecdsa.PrivateKey, token, keysJSON string, more map[string]string) string {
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
	files := map[string]string{"keys.json": keysJSON, "calls-list.jws": token, "signer": signer}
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

func composeList(t *testing.T, document, shop, desk *ecdsa.PrivateKey) string {
	t.Helper()
	return signDoc(t, document, Document{
		Issuer: egretIssuer, Freshness: egret.NewFreshness(time.Now(), time.Hour, 3), ContractVersion: ContractVersion,
		Entries: []Entry{
			{
				CallerEnvironment: callerEnv, CallerKey: jwkOf(&shop.PublicKey), CalleeEnvironment: calleeEnv,
				Entries: []string{composeEntry},
			},
			{
				CallerEnvironment: calleeEnv, CallerKey: jwkOf(&desk.PublicKey), CalleeEnvironment: callerEnv,
				Entries: []string{},
			},
		},
	})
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

// deskHTTPS terminates HTTPS before desk's published port, as a deployment's front door does, on every interface so
// shop's container reaches it as example.com, the name its certificate holds. It gives the certificate as PEM.
func deskHTTPS(t *testing.T) string {
	t.Helper()
	target, err := url.Parse(deskAddress)
	if err != nil {
		t.Fatal(err)
	}
	var listen net.ListenConfig
	listener, err := listen.Listen(context.Background(), "tcp", deskFront)
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewUnstartedServer(httputil.NewSingleHostReverseProxy(target))
	_ = front.Listener.Close()
	front.Listener = listener
	front.StartTLS()
	t.Cleanup(front.Close)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: front.Certificate().Raw}))
}

// shopStep is how the one tool step of a shop run ended: its status, its output and its error.
type shopStep struct {
	Status string         `json:"status"`
	Output map[string]any `json:"output"`
	Error  string         `json:"error"`
}

// ask starts one of shop's agents through shop's own front door and gives its run's id and its tool step. The step is
// what calls desk: shop's guard signs the call, so neither the test nor shop's worker holds a key.
func ask(t *testing.T, agent, key string) (string, shopStep) {
	t.Helper()
	request := shopRequest(t, http.MethodPost, "/"+agent, []byte(`{}`))
	request.Header.Set(door.IdempotencyKey, key)
	request.Header.Set("Prefer", "wait=25")
	var answer struct {
		RunID string `json:"runId"`
	}
	shopJSON(t, request, &answer)
	var detail struct {
		Steps []shopStep `json:"steps"`
	}
	shopJSON(t, shopRequest(t, http.MethodGet, "/api/runs/"+answer.RunID, nil), &detail)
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

func shopJSON(t *testing.T, request *http.Request, into any) {
	t.Helper()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || json.Unmarshal(body, into) != nil {
		t.Fatalf("shop answered %s with %d %s", request.URL.Path, response.StatusCode, body)
	}
}

// @obligation AC-99
// @obligation AC-94
// @obligation AC-93
// TestComposeCallsBetweenAgentsWithEgretStopped runs two runtime containers with Egret's document key pinned, the last
// verified list kept on disk and no Egret running. Shop's agent calls desk through shop's own guard: the guard signs
// the call with shop's key, checks the list, sends it over HTTPS to desk's front door and verifies desk's signed
// reply, so the listed call completes the run. A call to an entry the list does not give shop is refused by shop's
// guard before it leaves, and after desk restarts with Egret still stopped the listed call lands again.
func TestComposeCallsBetweenAgentsWithEgretStopped(t *testing.T) {
	if exec.CommandContext(context.Background(), "docker", "info").Run() != nil {
		t.Fatal("the calls between agents compose proof needs Docker")
	}
	document, shopKey, deskKey := newKey(t), newKey(t), newKey(t)
	token := composeList(t, document, shopKey, deskKey)
	der, err := x509.MarshalPKIXPublicKey(&document.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	shopFiles := map[string]string{"roots.pem": deskHTTPS(t)}
	for name, value := range shopProject() {
		shopFiles[name] = value
	}
	starters := `{"keys":[` + keyLine("starter", starterKey, `ask-refund:run","ask-cancel:run`) + `]}`
	deskKeys := `{"keys":[` + keyLine(door.AgentPrefix+"peers", composeAgent, composeEntry+":run") + `]}`
	env := []string{
		"BAORI_TEST_PEERS_DOCUMENT_KEY=" + base64.StdEncoding.EncodeToString(der),
		"BAORI_TEST_PEERS_AGENT_KEY=" + composeAgent,
		"BAORI_TEST_PEERS_SHOP_DIR=" + runtimeFolder(t, shopKey, token, starters, shopFiles),
		"BAORI_TEST_PEERS_DESK_DIR=" + runtimeFolder(t, deskKey, token, deskKeys, nil),
	}
	t.Cleanup(func() { compose(t, env, "down", "-v", "--remove-orphans") })
	compose(t, env, "down", "-v", "--remove-orphans")
	compose(t, env, "up", "-d", "--wait", "peers-shop", "peers-desk")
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
