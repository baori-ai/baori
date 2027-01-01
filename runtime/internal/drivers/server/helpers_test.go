package server_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const company = "acme"

const memoryKey = "memory-key-value-0123456789"

var errEngine = errors.New("the engine is down")

type fixed struct{}

func (fixed) Now() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC) }

type engine struct {
	mu        sync.Mutex
	calls     []string
	failStart error
	failStop  error
}

func (e *engine) Start(spec egret.ContainerSpec) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "start "+spec.Name+" "+spec.Image)
	return e.failStart
}

func (e *engine) StartWith(spec egret.ContainerSpec, _ map[string]string) error { return e.Start(spec) }

func (e *engine) Stop(spec egret.ContainerSpec) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "stop "+spec.Name+" "+spec.Image)
	return e.failStop
}

func (e *engine) seen() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.calls)
}

type pins struct {
	mu   sync.Mutex
	held []string
	fail error
}

func (p *pins) Pinned(context.Context, drivers.EnvironmentRef) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.held), p.fail
}

func (p *pins) pin(digest string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held = append(p.held, digest)
}

func (p *pins) unpin(digest string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held = slices.DeleteFunc(p.held, func(held string) bool { return held == digest })
}

type order struct {
	mu    sync.Mutex
	steps []string
	fail  error
}

func (o *order) add(step string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.steps = append(o.steps, step)
}

func (o *order) Point(_ context.Context, _ drivers.EnvironmentRef, digest string) error {
	o.add("point " + digest)
	return o.fail
}

type rig struct {
	driver *server.Driver
	engine *engine
	pins   *pins
	door   *order
	logs   *bytes.Buffer
	setup  drivertest.Setup
}

func newRig(t drivertest.T, change func(*server.Config)) rig {
	t.Helper()
	trusted, other := drivertest.NewSigner(t), drivertest.NewSigner(t)
	r := rig{engine: &engine{}, pins: &pins{}, door: &order{}, logs: &bytes.Buffer{}}
	service, err := controls.New(memory.New(), fixed{})
	if err != nil {
		t.Fatalf("controls: %v", err)
	}
	cfg := server.Config{
		Key: trusted.Public(), Engine: r.engine, Controls: service, Pins: r.pins, Door: r.door,
		Project: "baori", Dir: "/srv/baori", Volumes: []string{"data"}, Clock: fixed{}.Now,
		Log: slog.New(slog.NewTextHandler(r.logs, nil)),
	}
	if change != nil {
		change(&cfg)
	}
	r.driver = server.New(cfg)
	r.setup = drivertest.Setup{
		Driver:      r.driver,
		Location:    drivers.Location{Account: company, Region: "home", Tags: map[string]string{"baori.company": company}},
		Environment: drivers.Environment{Name: "production", Company: company, Tags: map[string]string{"tier": "a"}},
		PresentID:   "acme-production",
		Repository:  "registry.example.test/acme/agent",
		Trusted:     trusted, Other: other,
		Pin: r.pins.pin, Unpin: r.pins.unpin,
		Rollback: r.driver.Rollback, Current: r.driver.Current,
		Deleted:     func() []string { return nil },
		Changes:     func() int { return len(r.engine.seen()) + len(r.door.steps) },
		Secrets:     []string{memoryKey},
		Outputs:     func() []string { return append(r.engine.seen(), r.logs.String()) },
		Credentials: drivers.Credentials{Source: "the environment variable BAORI_MEMORY_KEY"},
	}
	return r
}

func setupOf(t drivertest.T) drivertest.Setup {
	t.Helper()
	return newRig(t, nil).setup
}

func memoryControls() *memory.Store {
	return memory.New()
}
