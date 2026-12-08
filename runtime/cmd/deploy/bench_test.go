package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

const (
	targetFlag  = "--target"
	estimate    = "--estimate"
	policyFlag  = "--first-policy-digest"
	runtimeRepo = "registry.example.test/baori/runtime"
	connRepo    = "registry.example.test/baori/connector"
	secretValue = "customer-credential-value"
)

// engine records every start and stop, and the settings each start was given.
type engine struct {
	mu        sync.Mutex
	calls     []string
	given     []map[string]string
	failStart error
}

func (e *engine) Start(spec egret.ContainerSpec) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "start "+spec.Image)
	return e.failStart
}

func (e *engine) StartWith(spec egret.ContainerSpec, settings map[string]string) error {
	e.mu.Lock()
	e.given = append(e.given, maps.Clone(settings))
	e.mu.Unlock()
	return e.Start(spec)
}

func (e *engine) Stop(spec egret.ContainerSpec) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "stop "+spec.Image)
	return nil
}

type bench struct {
	dir            string
	trusted, other *drivertest.Signer
	gens           map[*drivertest.Signer]twolock.Generation
	engine         *engine
	deps           Deps
	env            map[string]string
}

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{
		dir: t.TempDir(), engine: &engine{}, env: map[string]string{},
		gens: map[*drivertest.Signer]twolock.Generation{},
	}
	b.trusted, b.other = b.generation(t, "release-1"), b.generation(t, "release-0")
	records, err := json.Marshal(b.gens[b.trusted].Records(time.Now().Add(-time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	b.env[PinKeyFileKey] = b.file(t, "release-key.pub", records)
	b.file(t, "empty.pub", nil)
	b.file(t, "broken.pub", []byte("not a key"))
	b.deps = defaults()
	b.deps.Engine = func(Flags, drivers.ImageRef) (server.Engine, error) { return b.engine, nil }
	b.deps.Env = func(key string) string { return b.env[key] }
	b.pin(t, b.pinOf(t, b.trusted, 1))
	return b
}

// generation makes a release key generation and gives the signer of its ECDSA P-256 key, remembering the generation
// so pins signed by that signer carry its two locks.
func (b *bench) generation(t *testing.T, id string) *drivertest.Signer {
	t.Helper()
	g, err := twolock.NewGeneration(id, nil)
	if err != nil {
		t.Fatal(err)
	}
	signer := drivertest.SignerOf(g.Keys[0])
	b.gens[signer] = g
	return signer
}

// pinImage is the pin entry for a signed image, with the two locks of the signer's release key generation.
func (b *bench) pinImage(t *testing.T, signer *drivertest.Signer, image drivers.ImageRef) PinnedImage {
	t.Helper()
	pinned := pinnedOf(image)
	locks, err := imagesig.SignLocks(b.gens[signer], image.Payload)
	if err != nil {
		t.Fatal(err)
	}
	pinned.Locks = locks
	return pinned
}

func (b *bench) file(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(b.dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// pinOf is a pin with runtime n and connector n+100, both signed by signer.
func (b *bench) pinOf(t *testing.T, signer *drivertest.Signer, n int) Pin {
	t.Helper()
	return Pin{
		Runtime:   b.pinImage(t, signer, signer.Image(t, runtimeRepo, drivertest.Digest(n))),
		Connector: b.pinImage(t, signer, signer.Image(t, connRepo, drivertest.Digest(n+100))),
	}
}

// pin writes the local pin file the test-only setting names.
func (b *bench) pin(t *testing.T, pin Pin) {
	t.Helper()
	data, err := json.Marshal(pin)
	if err != nil {
		t.Fatal(err)
	}
	b.env[PinFileKey] = b.file(t, "runtime-pin.json", data)
}

func (b *bench) args(more ...string) []string {
	return append([]string{
		targetFlag, "server", "--company", companyName, "--state", filepath.Join(b.dir, "state.json"),
		flagCredentials, "the environment variable BAORI_TEST_SECRET",
	}, more...)
}

func (b *bench) run(t *testing.T, args []string) (Result, int, string) {
	t.Helper()
	var out, logs bytes.Buffer
	code := run(context.Background(), args, &out, &logs, b.deps)
	var result Result
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("the output %q is not one JSON line: %v", out.String(), err)
	}
	return result, code, out.String() + logs.String()
}

func (b *bench) seen() []string {
	b.engine.mu.Lock()
	defer b.engine.mu.Unlock()
	return append([]string{}, b.engine.calls...)
}
