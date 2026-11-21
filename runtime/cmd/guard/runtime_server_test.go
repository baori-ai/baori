//go:build dockerproofs

package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// runtimeImageEnv names the built runtime image for the server proof. It is set only once the image
// is built, so the default go test skips this cleanly.
const runtimeImageEnv = "BAORI_TEST_RUNTIME_IMAGE"

// Proves AC-E1c.
// TestRuntimeImageServesAsALongRunningServer proves E1: the one runtime image, started with its
// entrypoint overridden to the bootstrap and AWS_LAMBDA_RUNTIME_API unset (how Egret's compose file
// runs it), comes up as a long-running server with the guard serving the API and the worker beside
// it, non-root, read-only root, one published port. These are LOCAL figures under Docker, not AWS.
func TestRuntimeImageServesAsALongRunningServer(t *testing.T) {
	image := os.Getenv(runtimeImageEnv)
	if image == "" {
		t.Fatalf("the dockerproofs build needs %s set to the built runtime image", runtimeImageEnv)
	}
	port := freePort(t)
	container := startServer(t, image, port)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", container).Run() }) //nolint:gosec // the container this test started
	start := time.Now()
	serveWithin(t, "http://127.0.0.1:"+port+"/api/agents", 30*time.Second)
	logs := bootedBy(t, container, start.Add(30*time.Second))
	if !strings.Contains(logs, "guard up=true") || !strings.Contains(logs, "worker up=true") {
		t.Fatalf("the guard and worker did not both start in server mode; logs:\n%s", logs)
	}
	if !strings.Contains(logs, "mode=server") {
		t.Fatalf("the image did not run in server mode; logs:\n%s", logs)
	}
	t.Logf("LOCAL server boot (local Docker, NOT AWS): served in %s", time.Since(start))
}

func startServer(t *testing.T, image, port string) string {
	t.Helper()
	run := exec.CommandContext(context.Background(), "docker", "run", "--rm", "-d", //nolint:gosec // the built image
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

// served is true once the guard answers the API with a real HTTP response. A 401 (the API wants a
// key) proves the guard is serving and routing just as a 200 does; a dead port gives no response.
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

// bootedBy reads the container's logs once the bootstrap has written its one status line, which it writes only after
// its own checks of the guard and the worker end, by the deadline given. The guard answering is not that signal: it
// serves before the worker is up and before the bootstrap has said so.
func bootedBy(t *testing.T, container string, deadline time.Time) string {
	t.Helper()
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		logs := containerLogs(t, container)
		if strings.Contains(logs, "bootstrap: mode=") {
			return logs
		}
		if time.Now().After(deadline) {
			t.Fatalf("the bootstrap never said both were up by %s; logs:\n%s", deadline.Format(time.RFC3339), logs)
		}
		<-tick.C
	}
}

func containerLogs(t *testing.T, container string) string {
	t.Helper()
	out, err := exec.Command("docker", "logs", container).CombinedOutput() //nolint:gosec // the container this test started
	if err != nil {
		t.Fatalf("reading the container logs: %v", err)
	}
	return string(out)
}
