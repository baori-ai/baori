package server_test

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

const (
	policyKey = "BAORI_TRUST_POLICY_DIGEST"
	imageRepo = "registry.test/r"
	project   = "baori"
)

// configured is an engine that carries the settings and records what each start was given.
type configured struct {
	engine
	given []map[string]string
}

func (c *configured) StartWith(spec egret.ContainerSpec, settings map[string]string) error {
	c.mu.Lock()
	c.given = append(c.given, maps.Clone(settings))
	c.mu.Unlock()
	return c.Start(spec)
}

func attachWith(t *testing.T, d *server.Driver, digest string) drivers.EnvironmentRef {
	t.Helper()
	ctx := context.Background()
	location, err := d.CreateLocation(ctx, drivers.Location{Account: company, Region: "home"})
	if err != nil {
		t.Fatal(err)
	}
	env, err := d.AttachEnvironment(ctx, location, drivers.Environment{
		Name: "production", Company: company, Settings: map[string]string{policyKey: digest},
	})
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// @obligation AC-1 EF-04
// @obligation AC-4 EF-04
func TestAC4EF04TheTrustPolicySettingIsSetOnceAndReachesTheContainer(t *testing.T) {
	trusted := drivertest.NewSigner(t)
	engine := &configured{}
	d := server.New(server.Config{Key: trusted.Public(), Engine: engine, Project: project})
	first, second := drivertest.Digest(7), drivertest.Digest(8)
	env := attachWith(t, d, first)
	ctx := context.Background()
	if _, err := d.Deploy(ctx, env, trusted.Image(t, imageRepo, drivertest.Digest(1))); err != nil {
		t.Fatal(err)
	}
	attachWith(t, d, second)
	if _, err := d.Deploy(ctx, env, trusted.Image(t, imageRepo, drivertest.Digest(2))); err != nil {
		t.Fatal(err)
	}
	if len(engine.given) != 2 || engine.given[0][policyKey] != first || engine.given[1][policyKey] != first {
		t.Fatalf("the containers were given %v, want the first digest both times", engine.given)
	}
	if calls := engine.seen(); len(calls) == 0 || calls[0] != "start acme-production-"+drivertest.Digest(1)[7:19]+
		" "+drivertest.Digest(1) {
		t.Fatalf("the engine was asked %v, want the bare digest", calls)
	}
}

func TestAnEngineWithoutSettingsStartsNothingThatNeedsThem(t *testing.T) {
	trusted := drivertest.NewSigner(t)
	plain := &engine{}
	d := server.New(server.Config{Key: trusted.Public(), Engine: plain, Project: project})
	env := attachWith(t, d, drivertest.Digest(7))
	_, err := d.Deploy(context.Background(), env, trusted.Image(t, imageRepo, drivertest.Digest(1)))
	if !errors.Is(err, server.ErrSettings) || len(plain.seen()) != 0 {
		t.Fatalf("a plain engine gave %v and %v, want ErrSettings and nothing started", err, plain.seen())
	}
}
