package engine

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

const (
	nameAgent = "agent"
	project   = "baori"
	repo      = "registry.example.test/acme/agent"
	image     = "sha256:ffded68611987b175a36b72eb0c89fad76316ecb220ca2527938851baa206e32"
)

type call struct {
	Method string
	Path   string
	Body   map[string]any
}

// fakeSocket is a Docker Engine API stand-in on a unix socket that records every call and answers status for a path
// prefix when one is set.
type fakeSocket struct {
	mu     sync.Mutex
	calls  []call
	status map[string]int
	path   string
}

func newFakeSocket(t *testing.T) *fakeSocket {
	t.Helper()
	dir, err := os.MkdirTemp("", "eng")
	if err != nil {
		t.Fatalf("making a socket dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	f := &fakeSocket{status: map[string]int{}, path: filepath.Join(dir, "d.sock")}
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", f.path)
	if err != nil {
		t.Fatalf("listening on the socket: %v", err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: f, ReadHeaderTimeout: time.Second}}
	server.Start()
	t.Cleanup(server.Close)
	return f
}

func (f *fakeSocket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	f.mu.Lock()
	f.calls = append(f.calls, call{Method: r.Method, Path: r.URL.RequestURI(), Body: body})
	f.mu.Unlock()
	for prefix, status := range f.status {
		if strings.HasPrefix(r.Method+" "+r.URL.Path, prefix) {
			w.WriteHeader(status)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func spec() egret.ContainerSpec {
	return egret.ContainerSpec{Project: project, Name: nameAgent, Dir: "/var/lib/connector", Image: image}
}

// @obligation AC-19
// TestEngineFixedTemplateAndLabels proves start, stop and replace over a fake Docker socket send only the fixed
// template, pinned to the fixed repository by digest, with the three baori labels, and that a free image, a path or a
// shell in the spec is refused before any call reaches the engine.
func TestEngineFixedTemplateAndLabels(t *testing.T) {
	socket := newFakeSocket(t)
	socket.status["DELETE"] = http.StatusNotFound
	docker := New(socket.path, repo, "production", "r7")
	if err := docker.Start(spec()); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if err := docker.Start(spec()); err != nil {
		t.Fatalf("replace failed: %v", err)
	}
	if err := docker.Stop(spec()); err != nil {
		t.Fatalf("stop failed: %v", err)
	}
	created := createdBodies(t, socket)
	if len(created) != 2 {
		t.Fatalf("start and replace did not each create once: %+v", socket.calls)
	}
	for _, body := range created {
		assertTemplate(t, body)
	}
	refusesFreeSpecs(t, docker, socket)
}

func createdBodies(t *testing.T, socket *fakeSocket) []map[string]any {
	t.Helper()
	pinned := "fromImage=" + strings.ReplaceAll(repo, "/", "%2F") + "%40sha256%3A"
	var created []map[string]any
	for _, c := range socket.calls {
		if strings.HasPrefix(c.Path, "/v1.43/images/create") && !strings.Contains(c.Path, pinned) {
			t.Fatalf("the pull did not pin the fixed repository by digest: %s", c.Path)
		}
		if c.Body != nil {
			created = append(created, c.Body)
		}
	}
	return created
}

func refusesFreeSpecs(t *testing.T, docker *Docker, socket *fakeSocket) {
	t.Helper()
	bad := []egret.ContainerSpec{
		{Project: project, Name: nameAgent, Image: "nginx:latest"},
		{Project: project, Name: "../etc", Image: image},
		{Project: project + "; rm -rf /", Name: nameAgent, Image: image},
		{Project: project, Name: nameAgent, Image: image + " && sh"},
	}
	before := len(socket.calls)
	for _, s := range bad {
		if docker.Start(s) == nil {
			t.Fatalf("a free spec was started: %+v", s)
		}
	}
	if docker.Stop(bad[1]) == nil || len(socket.calls) != before {
		t.Fatalf("a free spec reached the engine")
	}
}

func assertTemplate(t *testing.T, body map[string]any) {
	t.Helper()
	for key := range body {
		if !slices.Contains([]string{"Image", "Labels", "User", "HostConfig"}, key) {
			t.Fatalf("the create body carries %q beyond the fixed template", key)
		}
	}
	if body["Image"] != repo+"@"+image || body["User"] != "2000" {
		t.Fatalf("the create body is not the pinned image as non-root: %+v", body)
	}
	labels, _ := body["Labels"].(map[string]any)
	want := map[string]any{LabelEnvironment: "production", LabelRelease: "r7", LabelDigest: image}
	if !maps.Equal(labels, want) {
		t.Fatalf("the container does not carry exactly the three labels: %+v", labels)
	}
	assertHost(t, body)
}

func assertHost(t *testing.T, body map[string]any) {
	t.Helper()
	host, _ := body["HostConfig"].(map[string]any)
	for _, forbidden := range []string{"Binds", "Privileged", "Mounts", "Cmd", "Entrypoint"} {
		if _, ok := host[forbidden]; ok {
			t.Fatalf("the host config carries %s", forbidden)
		}
	}
	if host["ReadonlyRootfs"] != true {
		t.Fatalf("the root filesystem is not read-only")
	}
}

// TestEngineSurfacesEngineErrors proves an engine error or an unreachable socket fails the call, and a stop of a
// container that is not there succeeds.
func TestEngineSurfacesEngineErrors(t *testing.T) {
	socket := newFakeSocket(t)
	docker := New(socket.path, repo, "p", "r")
	socket.status["POST /v1.43/containers/baori-agent/stop"] = http.StatusNotModified
	socket.status["DELETE"] = http.StatusNotFound
	if err := docker.Stop(spec()); err != nil {
		t.Fatalf("stopping a missing container failed: %v", err)
	}
	steps := []string{
		"POST /v1.43/images", "DELETE", "POST /v1.43/containers/create", "POST /v1.43/containers/baori-agent/start",
	}
	for _, prefix := range steps {
		socket.status = map[string]int{prefix: http.StatusInternalServerError}
		if docker.Start(spec()) == nil {
			t.Fatalf("an engine error at %s did not fail the start", prefix)
		}
	}
	socket.status = map[string]int{"POST /v1.43/containers/baori-agent/stop": http.StatusInternalServerError}
	if docker.Stop(spec()) == nil {
		t.Fatalf("an engine error did not fail the stop")
	}
	if New(filepath.Join(os.TempDir(), "absent.sock"), repo, "p", "r").Start(spec()) == nil {
		t.Fatalf("an unreachable socket did not fail")
	}
}
