package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// dockerSocket is a Docker Engine API stand-in that keeps the environment of every container created.
type dockerSocket struct {
	mu   sync.Mutex
	envs [][]string
}

func (s *dockerSocket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Env []string `json:"Env"`
	}
	data, _ := io.ReadAll(r.Body)
	if json.Unmarshal(data, &body) == nil && r.Method == http.MethodPost {
		s.mu.Lock()
		s.envs = append(s.envs, body.Env)
		s.mu.Unlock()
	}
	w.WriteHeader(http.StatusNoContent)
}

func listen(t *testing.T, s *dockerSocket) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "dep")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "d.sock")
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: s, ReadHeaderTimeout: time.Second}}
	server.Start()
	t.Cleanup(server.Close)
	return path
}

// @obligation AC-4 EF-04
func TestAC4EF04TheRealEngineHandsTheTrustPolicySettingToBothContainers(t *testing.T) {
	b := newBench(t)
	socket := &dockerSocket{}
	path := listen(t, socket)
	b.deps.Engine = dockerEngine(func(key string) string {
		if key == SocketKey {
			return path
		}
		return ""
	})
	result, code, _ := b.run(t, b.args(policyFlag, drivertest.Digest(50)))
	if code != 0 || !result.OK || result.Connector != drivertest.Digest(101) {
		t.Fatalf("deploy over the Docker socket gave %d %+v", code, result)
	}
	want := []string{TrustPolicyKey + "=" + drivertest.Digest(50)}
	created := 0
	for _, env := range socket.envs {
		if env != nil {
			created++
			if !slices.Equal(env, want) {
				t.Fatalf("a container was given %v, want %v", env, want)
			}
		}
	}
	if created != 2 {
		t.Fatalf("%d containers were given the setting, want the runtime and the connector", created)
	}
}
