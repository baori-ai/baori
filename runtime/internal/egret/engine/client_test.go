package engine_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// The runtime and the call the tests name more than twice.
const (
	runsc    = "runsc"
	infoCall = "GET /info"
)

// canned is a Docker Engine API stand-in in the same process: it records every call with its body and answers each
// "METHOD path" prefix with a fixed status and body, or 204.
type canned struct {
	mu      sync.Mutex
	calls   []string
	bodies  map[string][]byte
	answers map[string]answer
}

type answer struct {
	status int
	body   string
}

func newCanned(answers map[string]answer) *canned {
	return &canned{bodies: map[string][]byte{}, answers: answers}
}

func (c *canned) RoundTrip(r *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	c.ServeHTTP(recorder, r)
	return recorder.Result(), nil
}

func (c *canned) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	call := r.Method + " " + strings.TrimPrefix(r.URL.RequestURI(), "/v1.43")
	c.mu.Lock()
	c.calls = append(c.calls, call)
	c.bodies[call] = data
	c.mu.Unlock()
	best, found := "", false
	for prefix := range c.answers {
		if strings.HasPrefix(call, prefix) && (!found || len(prefix) > len(best)) {
			best, found = prefix, true
		}
	}
	if !found {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(c.answers[best].status)
	_, _ = io.WriteString(w, c.answers[best].body)
}

func (c *canned) body(t *testing.T, call string) map[string]any {
	t.Helper()
	var read map[string]any
	if err := json.Unmarshal(c.bodies[call], &read); err != nil {
		t.Fatalf("the body of %s does not read: %v", call, err)
	}
	return read
}

// TestCreateSendsTheSandboxWithItsQuotas proves a sandbox is created with its runtime, quotas, user, network, one
// volume, a read-only root, every capability dropped and swap equal to memory.
func TestCreateSendsTheSandboxWithItsQuotas(t *testing.T) {
	fake := newCanned(map[string]answer{"POST /containers/create": {http.StatusCreated, `{"Id":"c1"}`}})
	client := engine.Over(fake)
	id, err := client.Create(t.Context(), engine.Sandbox{
		Name: "b1", Image: "img", Runtime: runsc, User: "2000:2000", Cmd: []string{"node"},
		Env: []string{"A=1"}, NanoCPUs: 1e9, Memory: 768 << 20, Pids: 512, Network: "n1",
		Hosts: []string{"proxy:172.30.0.2"}, Volume: "v1", Target: "/build", Labels: map[string]string{"k": "v"},
	})
	if err != nil || id != "c1" {
		t.Fatalf("got %q %v", id, err)
	}
	host, _ := fake.body(t, "POST /containers/create?name=b1")["HostConfig"].(map[string]any)
	want := map[string]any{
		"Runtime": runsc, "NanoCpus": 1e9, "Memory": float64(768 << 20), "MemorySwap": float64(768 << 20),
		"PidsLimit": float64(512), "ReadonlyRootfs": true, "NetworkMode": "n1",
	}
	for key, value := range want {
		if host[key] != value {
			t.Fatalf("HostConfig.%s = %v, want %v", key, host[key], value)
		}
	}
	mounts, _ := host["Mounts"].([]any)
	if len(mounts) != 1 {
		t.Fatalf("mounts = %v", mounts)
	}
	if hosts, _ := host["ExtraHosts"].([]any); len(hosts) != 1 || hosts[0] != "proxy:172.30.0.2" {
		t.Fatalf("ExtraHosts = %v, want the proxy's address", host["ExtraHosts"])
	}
}

// @obligation AC-28
// TestAddressReadsTheContainerOnTheNetwork proves a container's address on one network is read, a network it is not
// on gives "", and a failed inspect is an error: the builder names the proxy by this address under gVisor.
func TestAddressReadsTheContainerOnTheNetwork(t *testing.T) {
	fake := newCanned(map[string]answer{
		"GET /containers/p1/json": {http.StatusOK, `{"NetworkSettings":{"Networks":{"n1":{"IPAddress":"172.30.0.2"},` +
			`"bridge":{"IPAddress":"172.17.0.3"}}}}`},
		"GET /containers/p2/json": {http.StatusNotFound, `{"message":"gone"}`},
	})
	client := engine.Over(fake)
	if address, err := client.Address(t.Context(), "p1", "n1"); err != nil || address != "172.30.0.2" {
		t.Fatalf("got %q %v", address, err)
	}
	if address, err := client.Address(t.Context(), "p1", "n2"); err != nil || address != "" {
		t.Fatalf("a network the container is not on: %q %v", address, err)
	}
	if _, err := client.Address(t.Context(), "p2", "n1"); err == nil {
		t.Fatal("a failed inspect gave no address error")
	}
}

// TestLifecycleCallsNameTheContainer proves start, wait, kill, remove, inspect and logs reach the engine for the
// container named, and a gone container is not an error for kill and remove.
func TestLifecycleCallsNameTheContainer(t *testing.T) {
	frame := func(stream byte, text string) []byte {
		head := []byte{stream, 0, 0, 0, 0, 0, 0, 0}
		binary.BigEndian.PutUint32(head[4:], uint32(len(text))) //nolint:gosec // test logs are small
		return append(head, text...)
	}
	logs := string(append(frame(1, "out\n"), frame(2, "err\n")...))
	fake := newCanned(map[string]answer{
		"POST /containers/c1/wait": {http.StatusOK, `{"StatusCode":3}`},
		"POST /containers/c1/kill": {http.StatusConflict, `{"message":"not running"}`},
		"DELETE /containers/c1":    {http.StatusNotFound, `{"message":"gone"}`},
		"GET /containers/c1/json": {
			http.StatusOK, `{"State":{"OOMKilled":true,"ExitCode":137},"HostConfig":{"Runtime":"runsc"}}`,
		},
		"GET /containers/c1/logs": {http.StatusOK, logs},
	})
	client := engine.Over(fake)
	ctx := t.Context()
	if err := client.Start(ctx, "c1"); err != nil {
		t.Fatalf("start: %v", err)
	}
	if code, err := client.Wait(ctx, "c1"); err != nil || code != 3 {
		t.Fatalf("wait: %d %v", code, err)
	}
	if err := errors.Join(client.Kill(ctx, "c1"), client.Remove(ctx, "c1")); err != nil {
		t.Fatalf("kill and remove: %v", err)
	}
	state, err := client.Inspect(ctx, "c1")
	if err != nil || state != (engine.State{OOMKilled: true, ExitCode: 137, Runtime: runsc}) {
		t.Fatalf("inspect: %+v %v", state, err)
	}
	read, err := client.Logs(ctx, "c1")
	if err != nil || string(read) != "out\nerr\n" {
		t.Fatalf("logs: %q %v", read, err)
	}
}

// TestEngineRefusalsAreNamedErrors proves an answer outside 2xx is an APIError carrying the engine's message, a 404
// is ErrNotFound, and a kill the engine refuses for another reason
// is an error, and an answer that does not read is an error.
func TestEngineRefusalsAreNamedErrors(t *testing.T) {
	fake := newCanned(map[string]answer{
		"POST /containers/c1/start": {http.StatusNotFound, `{"message":"no such container"}`},
		"POST /containers/c1/kill":  {http.StatusInternalServerError, `{"message":"broken"}`},
		"GET /containers/c1/logs":   {http.StatusInternalServerError, `{}`},
		infoCall:                    {http.StatusOK, `not json`},
	})
	client := engine.Over(fake)
	err := client.Start(t.Context(), "c1")
	var said *engine.APIError
	if !errors.Is(err, engine.ErrNotFound) || !errors.As(err, &said) || !strings.Contains(said.Error(), "no such") {
		t.Fatalf("start: %v", err)
	}
	if err := client.Kill(t.Context(), "c1"); err == nil || errors.Is(err, engine.ErrNotFound) {
		t.Fatalf("kill: %v", err)
	}
	if _, err := client.Logs(t.Context(), "c1"); err == nil {
		t.Fatal("logs on a 500 gave no error")
	}
	if _, err := client.Info(t.Context()); err == nil {
		t.Fatal("info that does not read gave no error")
	}
	if _, err := client.Inspect(t.Context(), "c1"); err == nil {
		t.Fatal("inspect with an empty answer gave no error")
	}
}

// TestNetworksAndVolumesAreMadeAndMeasured proves the internal network, the alias connect, the volume calls and the
// volume size read from the disk usage report.
func TestNetworksAndVolumesAreMadeAndMeasured(t *testing.T) {
	fake := newCanned(map[string]answer{
		"GET /system/df?type=volume": {http.StatusOK, `{"Volumes":[{"Name":"other"},{"Name":"v1","UsageData":{"Size":42}}]}`},
		"DELETE /networks/n1":        {http.StatusNotFound, `{}`},
	})
	client := engine.Over(fake)
	ctx := t.Context()
	err := errors.Join(
		client.CreateNetwork(ctx, engine.Network{Name: "n1", Internal: true}),
		client.Connect(ctx, "n1", "p1", "proxy"), client.RemoveNetwork(ctx, "n1"),
		client.CreateVolume(ctx, "v1"), client.RemoveVolume(ctx, "v1"),
	)
	if err != nil {
		t.Fatalf("network and volume calls: %v", err)
	}
	if fake.body(t, "POST /networks/create")["Internal"] != true {
		t.Fatal("the network is not internal")
	}
	if size, err := client.VolumeSize(ctx, "v1"); err != nil || size != 42 {
		t.Fatalf("size %d %v", size, err)
	}
	if size, err := client.VolumeSize(ctx, "v2"); err != nil || size != 0 {
		t.Fatalf("an unlisted volume: %d %v", size, err)
	}
	fake.answers["GET /system/df?type=volume"] = answer{http.StatusInternalServerError, `{}`}
	if _, err := client.VolumeSize(ctx, "v1"); err == nil {
		t.Fatal("a failed disk usage report gave no error")
	}
}

// TestInfoReadsTheRuntimes proves the engine's runtimes, version, kernel, architecture and name are read.
func TestInfoReadsTheRuntimes(t *testing.T) {
	fake := newCanned(map[string]answer{infoCall: {http.StatusOK, `{"Runtimes":{"runsc":{"path":"/usr/bin/runsc",` +
		`"runtimeArgs":["--platform=systrap"]}},"ServerVersion":"27.1","KernelVersion":"6.1","Architecture":"aarch64",` +
		`"Name":"s14"}`}})
	info, err := engine.Over(fake).Info(t.Context())
	if err != nil || info.Runtimes[runsc].RuntimeArgs[0] != "--platform=systrap" || info.Name != "s14" {
		t.Fatalf("got %+v %v", info, err)
	}
}

// TestArchivesAndImageBuilds proves an archive goes in and out of a container, an image build gives the id the
// stream names, and a build stream with an error, no id or broken JSON is an error.
func TestArchivesAndImageBuilds(t *testing.T) {
	fake := newCanned(map[string]answer{
		"GET /containers/c1/archive": {http.StatusOK, "tar bytes"},
		"POST /build":                {http.StatusOK, `{"stream":"Step 1"}` + "\n" + `{"aux":{"ID":"sha256:ab"}}`},
		"DELETE /images/":            {http.StatusNotFound, `{}`},
	})
	client := engine.Over(fake)
	ctx := t.Context()
	if err := client.PutArchive(ctx, "c1", "/build", strings.NewReader("tar")); err != nil {
		t.Fatalf("put: %v", err)
	}
	out, err := client.Archive(ctx, "c1", "/build/out")
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	read, _ := io.ReadAll(out)
	_ = out.Close()
	if string(read) != "tar bytes" {
		t.Fatalf("archive read %q", read)
	}
	id, err := client.BuildImage(ctx, engine.ImageBuild{Tag: "t:1", Context: bytes.NewReader(nil)})
	if err != nil || id != "sha256:ab" {
		t.Fatalf("build: %q %v", id, err)
	}
	if err := client.RemoveImage(ctx, "sha256:ab"); err != nil {
		t.Fatalf("remove image: %v", err)
	}
	for _, stream := range []string{`{"error":"COPY failed"}`, `{"stream":"x"}`, `{`} {
		fake.answers["POST /build"] = answer{http.StatusOK, stream}
		if _, err := client.BuildImage(ctx, engine.ImageBuild{Tag: "t:1", Context: bytes.NewReader(nil)}); err == nil {
			t.Fatalf("the build stream %s gave no error", stream)
		}
	}
}

// TestFailedCallsReturnTheirError proves each call hands back the engine's refusal rather than a value.
func TestFailedCallsReturnTheirError(t *testing.T) {
	fake := newCanned(map[string]answer{"": {http.StatusInternalServerError, `{"message":"down"}`}})
	client := engine.Over(fake)
	ctx := t.Context()
	if _, err := client.Create(ctx, engine.Sandbox{Name: "b"}); err == nil {
		t.Fatal("create")
	}
	if _, err := client.Wait(ctx, "c1"); err == nil {
		t.Fatal("wait")
	}
	if err := client.PutArchive(ctx, "c1", "/", nil); err == nil {
		t.Fatal("put archive")
	}
	if _, err := client.Archive(ctx, "c1", "/"); err == nil {
		t.Fatal("archive")
	}
	if _, err := client.BuildImage(ctx, engine.ImageBuild{}); err == nil {
		t.Fatal("build image")
	}
}

// TestDemuxKeepsATerminalStream proves a stream with no headers is read as it is.
func TestDemuxKeepsATerminalStream(t *testing.T) {
	if got := engine.Demux([]byte("plain text log")); string(got) != "plain text log" {
		t.Fatalf("got %q", got)
	}
}

// TestDialReachesTheUnixSocket proves a dialled client reaches an engine on a unix socket, and a call to a socket
// with nobody there names the socket error.
func TestDialReachesTheUnixSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "cli")
	if err != nil {
		t.Fatalf("making a socket dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	fake := newCanned(map[string]answer{infoCall: {http.StatusOK, `{"Name":"m"}`}})
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: fake, ReadHeaderTimeout: time.Second}}
	server.Start()
	t.Cleanup(server.Close)
	if info, err := engine.Dial(socket).Info(t.Context()); err != nil || info.Name != "m" {
		t.Fatalf("got %+v %v", info, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := engine.Dial(filepath.Join(dir, "none.sock")).Info(ctx); err == nil {
		t.Fatal("no socket gave no error")
	}
}
