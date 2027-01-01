package main

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-6 EF-04
// @obligation AC-55
func TestAC6EF04DeployChecksThePinWithBaorisReleaseKey(t *testing.T) {
	b := newBench(t)
	trusted := b.env[PinKeyFileKey]
	signed := b.pinOf(t, b.trusted, 1)
	unsigned := signed
	unsigned.Runtime.Signature = nil
	junk := signed
	junk.Runtime.Payload, junk.Runtime.Signature = []byte("{"), []byte("c2ln")
	cases := []struct {
		name, key string
		pin       Pin
		code      string
	}{
		{"an empty release key", filepath.Join(b.dir, "empty.pub"), signed, CodeKeyUnset},
		{"a release key that is not a key", filepath.Join(b.dir, "broken.pub"), signed, CodeKeyUnreadable},
		{"a release key file that is not there", filepath.Join(b.dir, "none.pub"), signed, CodeKeyUnreadable},
		{"an unsigned runtime", trusted, unsigned, chain.CodeDeployPinMismatch},
		{"a pin signed with another key", trusted, b.pinOf(t, b.other, 1), chain.CodeDeployPinMismatch},
		{
			"a connector signed with another key", trusted,
			Pin{Runtime: signed.Runtime, Connector: b.pinOf(t, b.other, 1).Connector},
			chain.CodeDeployPinMismatch,
		},
		{"a payload that is not simple-signing", trusted, junk, chain.CodeDeployPinMismatch},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b.pin(t, c.pin)
			b.env[PinKeyFileKey] = c.key
			result, code, _ := b.run(t, b.args())
			if code != exitRefused || result.Code != c.code || result.Recover == "" || result.Step == "" {
				t.Errorf("got %d %+v, want refused with %s, a step and a recovery", code, result, c.code)
			}
		})
	}
	if calls := b.seen(); len(calls) != 0 {
		t.Errorf("refused deploys changed the server: %v", calls)
	}
}

// @obligation AC-6 EF-04
func TestAC6EF04TheCustomersKeyFlagIsGone(t *testing.T) {
	b := newBench(t)
	result, code, _ := b.run(t, b.args("--key", filepath.Join(b.dir, "cosign.pub")))
	if code != exitRefused || result.Code != CodeBadFlag || result.Step != StepFlags || len(b.seen()) != 0 {
		t.Fatalf("--key gave %d %+v, want a refused unknown flag and nothing installed", code, result)
	}
}

// @obligation AC-6 EF-04
func TestAC6EF04TheEmbeddedReleaseKeyIsReadWithNoLocalKeyFile(t *testing.T) {
	key, err := releaseKey(func(string) string { return "" })
	var r *refusal
	switch {
	case len(embeddedReleaseKey) == 0:
		if !errors.As(err, &r) || r.code != CodeKeyUnset || key.ID != "" {
			t.Fatalf("the empty placeholder key gave %v, %v, want %s", key, err, CodeKeyUnset)
		}
	case err != nil || key.ID == "":
		t.Fatalf("the embedded release key is not a cosign public key: %v", err)
	}
}

// @obligation AC-1 EF-04
func TestAC1EF04AFreshServerGetsThePinnedRuntimeAndTheTrustPolicySetting(t *testing.T) {
	b := newBench(t)
	result, code, _ := b.run(t, b.args(policyFlag, drivertest.Digest(50)))
	if code != 0 || !result.OK || result.Digest != drivertest.Digest(1) || result.Connector != drivertest.Digest(101) {
		t.Fatalf("a fresh deploy gave %d %+v, want the pinned runtime and connector", code, result)
	}
	want := []string{"start " + drivertest.Digest(1), "start " + drivertest.Digest(101)}
	if calls := b.seen(); strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("the engine was asked %v, want %v", calls, want)
	}
	for _, given := range b.engine.given {
		if len(given) != 1 || given[TrustPolicyKey] != drivertest.Digest(50) {
			t.Fatalf("a container was given %v, want only %s", given, TrustPolicyKey)
		}
	}
}

// @obligation AC-4 EF-04
func TestAC4EF04ARerunOnlyUpdatesTheRuntimeAndKeepsTheSetting(t *testing.T) {
	b := newBench(t)
	first := []string{policyFlag, drivertest.Digest(50)}
	if result, code, _ := b.run(t, b.args(first...)); code != 0 || !result.OK {
		t.Fatalf("the first deploy gave %d %+v", code, result)
	}
	again := []string{policyFlag, drivertest.Digest(51)}
	if result, code, _ := b.run(t, b.args(again...)); code != 0 || result.Digest != drivertest.Digest(1) {
		t.Fatalf("the rerun gave %d %+v", code, result)
	}
	if calls := b.seen(); len(calls) != 2 {
		t.Fatalf("a rerun of the same pin changed the server: %v", calls)
	}
	b.pin(t, b.pinOf(t, b.trusted, 2))
	if result, code, _ := b.run(t, b.args(again...)); code != 0 || result.Digest != drivertest.Digest(2) {
		t.Fatalf("the update gave %d %+v", code, result)
	}
	for _, given := range b.engine.given {
		if given[TrustPolicyKey] != drivertest.Digest(50) {
			t.Fatalf("a rerun changed the trust policy setting: %v", b.engine.given)
		}
	}
}

// @obligation AC-56
// @obligation UE-35
func TestDeployRerunAndEstimate(t *testing.T) {
	b := newBench(t)
	for _, n := range []int{1, 2, 2} {
		b.pin(t, b.pinOf(t, b.trusted, n))
		result, code, _ := b.run(t, b.args())
		if code != 0 || !result.OK || result.Digest != drivertest.Digest(n) {
			t.Fatalf("deploy %d gave %d %+v", n, code, result)
		}
	}
	if starts := strings.Count(strings.Join(b.seen(), "\n"), "start"); starts != 4 {
		t.Errorf("the rerun started a container again: %v", b.seen())
	}
	estimateOnly(t, b)
}

// @obligation UE-35
// @obligation AC-48
// TestDeployHasNoRollbackFlag proves deploy no longer rolls back: the flag is an unknown option, refused before any
// change, so a rollback can only be asked for on the runtime road.
func TestDeployHasNoRollbackFlag(t *testing.T) {
	if _, err := parse([]string{"--rollback"}); err == nil {
		t.Fatal("deploy still parses --rollback")
	}
	b := newBench(t)
	result, code, _ := b.run(t, b.args("--rollback"))
	if code != exitRefused || result.Code != CodeBadFlag || result.Step != StepFlags {
		t.Fatalf("--rollback gave %d %+v, want a refused flag step", code, result)
	}
	if len(b.seen()) != 0 {
		t.Errorf("a refused --rollback touched the engine: %v", b.seen())
	}
}

func estimateOnly(t *testing.T, b *bench) {
	t.Helper()
	b.env[PinFileKey] = filepath.Join(b.dir, "no-pin.json")
	cost, code, _ := b.run(t, b.args(estimate, "--lanes", "4"))
	if code != 0 || cost.Estimate == nil || cost.Estimate.Label != drivers.EstimateLabel {
		t.Fatalf("estimate gave %d %+v", code, cost)
	}
	labelledEverywhere(t, cost.Estimate.Line)
}

func labelledEverywhere(t *testing.T, line string) {
	t.Helper()
	for _, number := range regexp.MustCompile(`\d+(\.\d+)?`).FindAllString(line, -1) {
		if !strings.Contains(line, number+" ") || !strings.Contains(line, "estimate") {
			t.Errorf("the number %s is printed without the word estimate: %q", number, line)
		}
	}
}

type limited struct {
	drivers.Driver
	estimate, location, attach, access error
}

func (l limited) VerifyAccess(context.Context, drivers.Credentials) (drivers.Access, error) {
	return drivers.Access{Missing: []string{"container engine"}}, l.access
}

func (l limited) CreateLocation(context.Context, drivers.Location) (drivers.LocationRef, error) {
	return drivers.LocationRef{ID: "l"}, l.location
}

func (l limited) AttachEnvironment(context.Context, drivers.LocationRef,
	drivers.Environment,
) (drivers.EnvironmentRef, error) {
	return drivers.EnvironmentRef{ID: "e"}, l.attach
}

func (l limited) EstimateCost(context.Context, drivers.EnvironmentRef, drivers.Scaling) (drivers.Estimate, error) {
	return drivers.Estimate{}, l.estimate
}

func TestDeployFailuresNameTheStepAndRecovery(t *testing.T) {
	b := newBench(t)
	broken := errors.New("broken")
	register := func(name string, d drivers.Driver, err error) {
		b.deps.Targets[name] = func(Options) (drivers.Driver, error) { return d, err }
	}
	register("missing", limited{}, nil)
	register("refusing", limited{access: broken}, nil)
	register("broken", nil, broken)
	cases := []struct {
		name, code, step string
		args             []string
	}{
		{"a bad flag", CodeBadFlag, StepFlags, []string{"--lanes", "many"}},
		{"a first policy digest that is no digest", CodeBadFlag, StepFlags, []string{policyFlag, "sha256:no"}},
		{"an unknown target", CodeUnknownTarget, StepFlags, []string{targetFlag, "moon"}},
		{"a target that will not build", CodeAccess, StepReach, []string{targetFlag, "broken", estimate}},
		{"missing access", CodeAccess, StepReach, []string{targetFlag, "missing", estimate}},
		{"a refused access check", CodeAccess, StepReach, []string{targetFlag, "refusing", estimate}},
		{"a rollback flag that is gone", CodeBadFlag, StepFlags, []string{"--rollback"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result, code, _ := b.run(t, b.args(c.args...))
			if code != exitRefused || result.Code != c.code || result.Step != c.step || result.Recover == "" {
				t.Errorf("got %d %+v, want %s at %q with a recovery", code, result, c.code, c.step)
			}
		})
	}
	b.engine.failStart = broken
	if result, _, _ := b.run(t, b.args()); result.Code != CodeFailed {
		t.Errorf("a container that does not start gave %+v", result)
	}
}

func TestDeployTargetsThatCannotDoEverything(t *testing.T) {
	b := newBench(t)
	broken := errors.New("broken")
	shapes := map[string]limited{
		"no-estimate": {estimate: broken}, "no-location": {location: broken}, "no-environment": {attach: broken},
	}
	for name, shape := range shapes {
		accessible := shape
		b.deps.Targets[name] = func(Options) (drivers.Driver, error) { return grants{accessible}, nil }
	}
	for name := range shapes {
		args := []string{targetFlag, name}
		if name == "no-estimate" {
			args = append(args, estimate)
		}
		if result, code, _ := b.run(t, b.args(args...)); code != exitRefused || result.Code == "" {
			t.Errorf("%v gave %d %+v, want a named refusal", args, code, result)
		}
	}
	b.deps.Engine = noEngine
	if result, _, _ := b.run(t, b.args(estimate)); result.Code != CodeNoEngine {
		t.Errorf("a build with no engine gave %+v", result)
	}
}

type grants struct{ limited }

func (grants) VerifyAccess(context.Context, drivers.Credentials) (drivers.Access, error) {
	return drivers.Access{Missing: []string{"controls"}}, nil
}
