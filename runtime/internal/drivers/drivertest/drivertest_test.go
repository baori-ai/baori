package drivertest_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

const secret = "customer-secret-value"

var errBroken = errors.New("broken")

type engine struct {
	mu    sync.Mutex
	calls int
}

func (e *engine) Start(egret.ContainerSpec) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	return nil
}

func (e *engine) StartWith(spec egret.ContainerSpec, _ map[string]string) error { return e.Start(spec) }

func (e *engine) Stop(egret.ContainerSpec) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	return nil
}

type pins struct {
	mu   sync.Mutex
	held []string
}

func (p *pins) Pinned(context.Context, drivers.EnvironmentRef) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.held), nil
}

func (p *pins) pin(d string) { p.mu.Lock(); defer p.mu.Unlock(); p.held = append(p.held, d) }

func (p *pins) unpin(d string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held = slices.DeleteFunc(p.held, func(h string) bool { return h == d })
}

type broken struct {
	drivers.Driver
	location  error
	attach    error
	deploy    func(drivers.Release, error) (drivers.Release, error)
	estimate  func(drivers.Estimate) drivers.Estimate
	estimErr  error
	inventory func([]drivers.Item, error) ([]drivers.Item, error)
	remove    func(drivers.Removed, error) (drivers.Removed, error)
}

func (b broken) CreateLocation(ctx context.Context, l drivers.Location) (drivers.LocationRef, error) {
	ref, err := b.Driver.CreateLocation(ctx, l)
	return ref, errors.Join(err, b.location)
}

func (b broken) AttachEnvironment(ctx context.Context, l drivers.LocationRef,
	e drivers.Environment,
) (drivers.EnvironmentRef, error) {
	ref, err := b.Driver.AttachEnvironment(ctx, l, e)
	return ref, errors.Join(err, b.attach)
}

func (b broken) Deploy(ctx context.Context, e drivers.EnvironmentRef, i drivers.ImageRef) (drivers.Release, error) {
	release, err := b.Driver.Deploy(ctx, e, i)
	if b.deploy != nil {
		return b.deploy(release, err)
	}
	return release, err
}

func (b broken) EstimateCost(ctx context.Context, e drivers.EnvironmentRef,
	s drivers.Scaling,
) (drivers.Estimate, error) {
	estimate, err := b.Driver.EstimateCost(ctx, e, s)
	if b.estimate != nil {
		estimate = b.estimate(estimate)
	}
	return estimate, errors.Join(err, b.estimErr)
}

func (b broken) Inventory(ctx context.Context, l drivers.LocationRef) ([]drivers.Item, error) {
	items, err := b.Driver.Inventory(ctx, l)
	if b.inventory != nil {
		return b.inventory(items, err)
	}
	return items, err
}

func (b broken) Remove(ctx context.Context, e drivers.EnvironmentRef) (drivers.Removed, error) {
	removed, err := b.Driver.Remove(ctx, e)
	if b.remove != nil {
		return b.remove(removed, err)
	}
	return removed, err
}

func fresh(t drivertest.T) drivertest.Setup {
	t.Helper()
	trusted := drivertest.NewSigner(t)
	e, p := &engine{}, &pins{}
	d := server.New(server.Config{Key: trusted.Public(), Engine: e, Pins: p, Volumes: []string{"data"}})
	return drivertest.Setup{
		Driver: d, Location: drivers.Location{Account: "a", Tags: map[string]string{"owner": "a"}},
		Environment: drivers.Environment{Name: "prod", Company: "a"}, Repository: "registry.test/a/agent",
		PresentID: "acme-production",
		Trusted:   trusted, Other: drivertest.NewSigner(t), Pin: p.pin, Unpin: p.unpin,
		Rollback: d.Rollback, Current: d.Current, Deleted: func() []string { return nil },
		Changes: func() int { e.mu.Lock(); defer e.mu.Unlock(); return e.calls },
		Secrets: []string{secret}, Outputs: func() []string { return nil },
	}
}

type recorder struct {
	ctx    context.Context
	failed []string
}

func (r *recorder) Helper()                  {}
func (r *recorder) Context() context.Context { return r.ctx }

func (r *recorder) Errorf(format string, args ...any) {
	r.failed = append(r.failed, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	runtime.Goexit()
}

func verdict(t *testing.T, check func(drivertest.T, drivertest.Setup), s drivertest.Setup) []string {
	t.Helper()
	r := &recorder{ctx: t.Context()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		check(r, s)
	}()
	<-done
	return r.failed
}

func TestTheSuitePassesTheServerDriver(t *testing.T) {
	drivertest.Run(t, fresh)
	if got := len(drivertest.Checks()); got != 10 {
		t.Errorf("the suite has %d checks, want 10", got)
	}
}

type mutate func(b *broken, s *drivertest.Setup)

func wrap(change mutate) func(t *testing.T) drivertest.Setup {
	return func(t *testing.T) drivertest.Setup {
		t.Helper()
		s := fresh(t)
		b := &broken{Driver: s.Driver}
		change(b, &s)
		s.Driver = *b
		return s
	}
}

type brokenCase struct {
	name   string
	check  func(drivertest.T, drivertest.Setup)
	change mutate
}

type (
	items   = []drivers.Item
	release = drivers.Release
)

func dropItems(items, error) (items, error) { return nil, nil }

func failItems(items, error) (items, error) { return nil, errBroken }

func untagged(items, error) (items, error) { return items{{Kind: "x", ID: "y"}}, nil }

func keepNothing(r release, err error) (release, error) { r.Kept = nil; return r, err }

func refuse(r release, _ error) (release, error) { return r, errBroken }

func accept(r release, _ error) (release, error) { return r, nil }

func removeAndDeployCases() []brokenCase {
	remove, deploy := drivertest.RemoveNeverDeletesData, drivertest.DeployKeepsPinnedVersions
	deleted := func(_ *broken, s *drivertest.Setup) { s.Deleted = func() []string { return []string{"volume"} } }
	return []brokenCase{
		{"deleted data", remove, deleted},
		{"a remove that lists nothing", remove, func(b *broken, _ *drivertest.Setup) {
			b.remove = func(drivers.Removed, error) (drivers.Removed, error) { return drivers.Removed{}, nil }
		}},
		{"a refused remove", remove, func(b *broken, _ *drivertest.Setup) {
			b.remove = func(r drivers.Removed, _ error) (drivers.Removed, error) { return r, errBroken }
		}},
		{"kept data gone from the inventory", remove, func(b *broken, _ *drivertest.Setup) { b.inventory = dropItems }},
		{"a refused inventory after remove", remove, func(b *broken, _ *drivertest.Setup) { b.inventory = failItems }},
		{"a pinned release not kept", deploy, func(b *broken, _ *drivertest.Setup) { b.deploy = keepNothing }},
		{"a refused rollback", deploy, func(_ *broken, s *drivertest.Setup) {
			s.Rollback = func(context.Context, drivers.EnvironmentRef) (release, error) { return release{}, errBroken }
		}},
		{"a rollback that goes elsewhere", deploy, func(_ *broken, s *drivertest.Setup) {
			s.Current = func(drivers.EnvironmentRef) string { return "elsewhere" }
		}},
		{"an unpinned release kept", deploy, func(_ *broken, s *drivertest.Setup) { s.Unpin = func(string) {} }},
		{"deploy deleting", deploy, deleted},
	}
}

func otherCases() []brokenCase {
	inventory, estimate := drivertest.InventoryByTags, drivertest.EstimateAlwaysLabelled
	return []brokenCase{
		{"a refused location", inventory, func(b *broken, _ *drivertest.Setup) { b.location = errBroken }},
		{"a refused environment", inventory, func(b *broken, _ *drivertest.Setup) { b.attach = errBroken }},
		{"a refused deploy", inventory, func(b *broken, _ *drivertest.Setup) { b.deploy = refuse }},
		{"an unlabelled estimate", estimate, func(b *broken, _ *drivertest.Setup) {
			b.estimate = func(e drivers.Estimate) drivers.Estimate { e.Label = "price"; return e }
		}},
		{"a refused estimate", estimate, func(b *broken, _ *drivertest.Setup) { b.estimErr = errBroken }},
		{"an empty inventory", inventory, func(b *broken, _ *drivertest.Setup) { b.inventory = dropItems }},
		{"an untagged item", inventory, func(b *broken, _ *drivertest.Setup) { b.inventory = untagged }},
		{"a refused inventory", inventory, func(b *broken, _ *drivertest.Setup) { b.inventory = failItems }},
		{"an unsigned image taken", drivertest.RefusesUnsignedAndWrongKey, func(b *broken, _ *drivertest.Setup) {
			b.deploy = accept
		}},
		{"a secret in an output", drivertest.NoSecretInOutputs, func(_ *broken, s *drivertest.Setup) {
			s.Outputs = func() []string { return []string{"token=" + secret} }
		}},
	}
}

func TestTheSuiteFailsABrokenDriver(t *testing.T) {
	for _, c := range slices.Concat(removeAndDeployCases(), otherCases(), ownerCases()) {
		t.Run(c.name, func(t *testing.T) {
			if failed := verdict(t, c.check, wrap(c.change)(t)); len(failed) == 0 {
				t.Errorf("the check passed a driver with %s", c.name)
			}
		})
	}
}

func TestSignerMakesImagesTheVerifierTakes(t *testing.T) {
	s := drivertest.NewSigner(t)
	key, err := imagesig.ParseKey(s.PublicPEM(t))
	if err != nil {
		t.Fatal(err)
	}
	image := s.Image(t, "registry.test/a", drivertest.Digest(1))
	if err := imagesig.Verify(key, image.Digest, image.Payload, image.Signature); err != nil {
		t.Errorf("the signed image was refused: %v", err)
	}
	if drivertest.Digest(1) == drivertest.Digest(2) {
		t.Errorf("two releases share a digest")
	}
}
