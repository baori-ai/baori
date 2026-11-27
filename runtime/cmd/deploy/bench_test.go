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

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

const (
	keyFlag     = "--key"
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
	engine         *engine
	deps           Deps
	env            map[string]string
}

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{
		dir: t.TempDir(), trusted: drivertest.NewSigner(t), other: drivertest.NewSigner(t), engine: &engine{},
		env: map[string]string{},
	}
	b.file(t, "cosign.pub", b.trusted.PublicPEM(t))
	b.file(t, "empty.pub", nil)
	b.file(t, "broken.pub", []byte("not a key"))
	b.deps = defaults()
	b.deps.Engine = func(Flags, drivers.ImageRef) (egret.ContainerEngine, error) { return b.engine, nil }
	b.deps.Env = func(key string) string { return b.env[key] }
	b.pin(t, b.pinOf(t, b.trusted, 1))
	return b
}

func (b *bench) file(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(b.dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func pinnedOf(image drivers.ImageRef) PinnedImage {
	return PinnedImage{Image: image.Repository + "@" + image.Digest, Payload: image.Payload, Signature: image.Signature}
}

// pinOf is a pin with runtime n and connector n+100, both signed by signer.
func (b *bench) pinOf(t *testing.T, signer *drivertest.Signer, n int) Pin {
	t.Helper()
	return Pin{
		Runtime:   pinnedOf(signer.Image(t, runtimeRepo, drivertest.Digest(n))),
		Connector: pinnedOf(signer.Image(t, connRepo, drivertest.Digest(n+100))),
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

func (b *bench) key() []string { return []string{keyFlag, filepath.Join(b.dir, "cosign.pub")} }

func (b *bench) args(more ...string) []string {
	return append([]string{
		targetFlag, "server", "--company", "acme", "--state", filepath.Join(b.dir, "state.json"),
		"--credentials", "the environment variable BAORI_TEST_SECRET",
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
