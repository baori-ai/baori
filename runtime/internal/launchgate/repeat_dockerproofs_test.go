//go:build dockerproofs

package launchgate_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

const (
	imageEnv     = "BAORI_TEST_RUNTIME_IMAGE"
	defaultImage = "baori-runtime"
	entryPath    = "/support/refunds"
	parallel     = 50
	ticket       = `{"id":"1","subject":"s","body":"b","orderId":"1042","customerId":"c"}`
	routes       = `{"entries":1,"routes":[{"kind":"http","address":"` + entryPath + `","agent":"refund",` +
		`"file":"entries/agents.ts","auth":{"kind":"api-key","scope":"support"},"public":false,` +
		`"rateLimit":{"count":1000,"per":"min"}}]}`
)

// guard is one released runtime image started as a long-running server with the refund agent and one http route.
type guard struct {
	t    *testing.T
	base string
	key  string
}

func startGuard(t *testing.T) *guard {
	t.Helper()
	image := os.Getenv(imageEnv)
	if image == "" {
		image = defaultImage
	}
	if err := docker("image", "inspect", image).Run(); err != nil {
		t.Fatalf("no Docker or no runtime image %s: %v", image, err)
	}
	key := rand.Text()
	folder := project(t, key)
	run := docker("run", "-d", "--rm", "--entrypoint", "/var/task/bootstrap",
		"--read-only", "--tmpfs", "/tmp", "-e", "BAORI_GUARD_ADDR=0.0.0.0:4317",
		"-v", filepath.Join(folder, "plans")+":/var/task/plans:ro",
		"-v", filepath.Join(folder, "entries.json")+":/var/task/entries.json:ro",
		"-v", filepath.Join(folder, "keys.json")+":/var/task/.baori/keys.json:ro",
		"-p", "127.0.0.1::4317", image)
	id, err := run.Output()
	if err != nil {
		t.Fatalf("starting the runtime image: %v", err)
	}
	container := strings.TrimSpace(string(id))
	t.Cleanup(func() { _ = docker("rm", "-f", container).Run() })
	port, err := docker("port", container, "4317/tcp").Output()
	if err != nil {
		t.Fatalf("reading the published port: %v", err)
	}
	g := &guard{t: t, key: key, base: "http://" + strings.TrimSpace(strings.Split(string(port), "\n")[0])}
	g.ready(container)
	return g
}

// docker runs one docker command of this proof.
func docker(args ...string) *exec.Cmd {
	return exec.CommandContext(context.Background(), "docker", args...) //nolint:gosec // this proof's own arguments
}

// project writes the refund agent's compiled plan, the one http route and one operator key into a folder the
// container reads. The dev key passes from the guard's own machine only, so the calls carry a named key.
func project(t *testing.T, key string) string {
	t.Helper()
	folder := t.TempDir()
	plan, err := os.ReadFile("../../../packages/contract/examples/refund/plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	plans := filepath.Join(folder, "plans")
	hashed := `{"keys":[{"name":"gate","hash":"` + keys.Hash(key) + `","permissions":["operator"]}]}`
	for _, step := range []error{
		os.Chmod(folder, 0o755), os.Mkdir(plans, 0o755), //nolint:gosec // the container user reads them
		os.WriteFile(filepath.Join(plans, "refund.json"), plan, 0o644),             //nolint:gosec // read by the container
		os.WriteFile(filepath.Join(folder, "entries.json"), []byte(routes), 0o644), //nolint:gosec // read by it too
		os.WriteFile(filepath.Join(folder, "keys.json"), []byte(hashed), 0o644),    //nolint:gosec // a hash, read by it
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	return folder
}

// ready polls until the guard lists the refund agent, within a bounded deadline.
func (g *guard) ready(container string) {
	deadline := time.Now().Add(60 * time.Second)
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for time.Now().Before(deadline) {
		if status, body, _ := g.call(http.MethodGet, "/api/agents", "", ""); status == http.StatusOK &&
			strings.Contains(body, `"refund"`) {
			return
		}
		<-tick.C
	}
	logs, _ := docker("logs", container).CombinedOutput()
	g.t.Fatalf("the guard never listed the refund agent; logs:\n%s", logs)
}

func (g *guard) call(method, path, key, body string) (int, string, http.Header) {
	request, _ := http.NewRequestWithContext(context.Background(), method, g.base+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+g.key)
	request.Header.Set("Content-Type", "application/json")
	if key != "" {
		request.Header.Set(door.IdempotencyKey, key)
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, err.Error(), nil
	}
	defer func() { _ = answer.Body.Close() }()
	read, _ := io.ReadAll(answer.Body)
	return answer.StatusCode, string(read), answer.Header
}

// enter makes one entry call with a key and gives the run id it answers.
func (g *guard) enter(key string) (string, http.Header) {
	status, body, header := g.call(http.MethodPost, entryPath, key, ticket)
	var started struct {
		RunID string `json:"runId"`
	}
	_ = json.Unmarshal([]byte(body), &started)
	if status != http.StatusAccepted && status != http.StatusOK {
		g.t.Errorf("an entry call gave %d %s", status, body)
	}
	return started.RunID, header
}

// runs counts every run the guard holds.
func (g *guard) runs() int {
	status, body, _ := g.call(http.MethodGet, "/api/runs", "", "")
	var listed struct {
		Runs []json.RawMessage `json:"runs"`
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &listed) != nil {
		g.t.Fatalf("listing the runs gave %d %s", status, body)
	}
	return len(listed.Runs)
}

// Proves the launch-gate item "a repeated entry call starts no second run (framework)".
// @obligation AC-84
func TestLaunchGateRepeatedEntryCallStartsNoSecondRun(t *testing.T) {
	g := startGuard(t)
	ids := make([]string, parallel)
	var group sync.WaitGroup
	for i := range parallel {
		group.Go(func() { ids[i], _ = g.enter("order-1042") })
	}
	group.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("fifty parallel entry calls with one key gave run ids %v, want one", ids)
		}
	}
	if got := g.runs(); got != 1 {
		t.Fatalf("%d runs exist after fifty calls with one key, want exactly one", got)
	}
}

// @obligation AC-85
func TestRetryReturnsTheFirstRun(t *testing.T) {
	g := startGuard(t)
	first, _ := g.enter("order-2001")
	deadline := time.Now().Add(30 * time.Second)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for time.Now().Before(deadline) {
		if status, _, _ := g.call(http.MethodGet, "/api/runs/"+first, "", ""); status == http.StatusOK {
			break
		}
		<-tick.C
	}
	again, header := g.enter("order-2001")
	if again != first || header.Get(door.Replayed) != "true" {
		t.Fatalf("the retry answered run %s (replayed %q), want the first run %s", again, header.Get(door.Replayed), first)
	}
	if got := g.runs(); got != 1 {
		t.Fatalf("%d runs exist after a retry, want the first run alone", got)
	}
}
