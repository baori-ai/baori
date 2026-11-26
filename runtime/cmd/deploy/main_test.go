package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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
	repository  = "registry.example.test/acme/agent"
	secretValue = "customer-credential-value"
)

type engine struct {
	mu        sync.Mutex
	calls     []string
	failStart error
}

func (e *engine) Start(spec egret.ContainerSpec) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "start "+spec.Image)
	return e.failStart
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
}

func newBench(t *testing.T) bench {
	t.Helper()
	b := bench{dir: t.TempDir(), trusted: drivertest.NewSigner(t), other: drivertest.NewSigner(t), engine: &engine{}}
	b.file(t, "cosign.pub", b.trusted.PublicPEM(t))
	b.file(t, "empty.pub", nil)
	b.file(t, "broken.pub", []byte("not a key"))
	b.deps = defaults()
	b.deps.Engine = func(Flags) (egret.ContainerEngine, error) { return b.engine, nil }
	return b
}

func (b bench) file(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(b.dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (b bench) signed(t *testing.T, signer *drivertest.Signer, n int) []string {
	t.Helper()
	image := signer.Image(t, repository, drivertest.Digest(n))
	return []string{
		"--image", repository + "@" + image.Digest,
		"--payload", b.file(t, "payload", image.Payload), "--signature", b.file(t, "signature", image.Signature),
	}
}

func (b bench) args(more ...string) []string {
	return append([]string{
		targetFlag, "server", "--company", "acme", "--state", filepath.Join(b.dir, "state.json"),
		"--credentials", "the environment variable BAORI_TEST_SECRET",
	}, more...)
}

func (b bench) run(t *testing.T, args []string) (Result, int, string) {
	t.Helper()
	var out, logs bytes.Buffer
	code := run(context.Background(), args, &out, &logs, b.deps)
	var result Result
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("the output %q is not one JSON line: %v", out.String(), err)
	}
	return result, code, out.String() + logs.String()
}

// @obligation AC-55
func TestDeployRefusesUnsignedAndWrongKey(t *testing.T) {
	b := newBench(t)
	key := []string{keyFlag, filepath.Join(b.dir, "cosign.pub")}
	good := b.signed(t, b.trusted, 1)
	mismatch := append(append([]string{}, good...), "--image", repository+"@"+drivertest.Digest(2))
	cases := []struct {
		name string
		args []string
		code string
	}{
		{"no trusted key", good, CodeKeyUnset},
		{"an empty key file", append([]string{keyFlag, filepath.Join(b.dir, "empty.pub")}, good...), CodeKeyUnset},
		{
			"a key file that is not a key", append([]string{keyFlag, filepath.Join(b.dir, "broken.pub")}, good...),
			CodeKeyUnreadable,
		},
		{
			"a key file that is not there", append([]string{keyFlag, filepath.Join(b.dir, "none.pub")}, good...),
			CodeKeyUnreadable,
		},
		{"an image named by tag only", append(key, "--image", repository+":latest"), CodeTagOnly},
		{"an unsigned image", append(key, "--image", repository+"@"+drivertest.Digest(1)), CodeUnsigned},
		{"an image signed with another key", append(key, b.signed(t, b.other, 1)...), CodeWrongKey},
		{"a payload naming another digest", append(key, mismatch...), CodeDigestMismatch},
		{"a payload that is not simple-signing", append(key, "--image", repository+"@"+drivertest.Digest(1),
			"--payload", b.file(t, "junk", []byte("{")), "--signature", b.file(t, "sig", []byte("c2ln"))), CodeTampered},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result, code, _ := b.run(t, b.args(c.args...))
			if code != exitRefused || result.Code != c.code || result.Recover == "" || result.Step == "" {
				t.Errorf("got %d %+v, want refused with %s, a step and a recovery", code, result, c.code)
			}
		})
	}
	if calls := b.engine.calls; len(calls) != 0 {
		t.Errorf("refused deploys changed the server: %v", calls)
	}
	if flags, _ := parse(nil); flags.Key != "" {
		t.Errorf("deploy has a default key %q, want none", flags.Key)
	}
}

// @obligation AC-56
// @obligation UE-35
func TestDeployRerunAndEstimate(t *testing.T) {
	b := newBench(t)
	key := []string{keyFlag, filepath.Join(b.dir, "cosign.pub")}
	for _, n := range []int{1, 2, 2} {
		result, code, _ := b.run(t, b.args(append(key, b.signed(t, b.trusted, n)...)...))
		if code != 0 || !result.OK || result.Digest != drivertest.Digest(n) {
			t.Fatalf("deploy %d gave %d %+v", n, code, result)
		}
	}
	if starts := strings.Count(strings.Join(b.engine.calls, "\n"), "start"); starts != 2 {
		t.Errorf("the rerun started a container again: %v", b.engine.calls)
	}
	estimateOnly(t, b, key)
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
	key := []string{keyFlag, filepath.Join(b.dir, "cosign.pub")}
	result, code, _ := b.run(t, b.args(append(key, "--rollback")...))
	if code != exitRefused || result.Code != CodeBadFlag || result.Step != StepFlags {
		t.Fatalf("--rollback gave %d %+v, want a refused flag step", code, result)
	}
	if len(b.engine.calls) != 0 {
		t.Errorf("a refused --rollback touched the engine: %v", b.engine.calls)
	}
}

func estimateOnly(t *testing.T, b bench, key []string) {
	t.Helper()
	cost, code, _ := b.run(t, b.args(append(key, estimate, "--lanes", "4")...))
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
	key := []string{keyFlag, filepath.Join(b.dir, "cosign.pub")}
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
		{"an unknown target", CodeUnknownTarget, StepFlags, append(key, targetFlag, "moon")},
		{"a target that will not build", CodeAccess, StepReach, append(key, targetFlag, "broken", estimate)},
		{"missing access", CodeAccess, StepReach, append(key, targetFlag, "missing", estimate)},
		{"a refused access check", CodeAccess, StepReach, append(key, targetFlag, "refusing", estimate)},
		{"a rollback flag that is gone", CodeBadFlag, StepFlags, append(key, "--rollback")},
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
	if result, _, _ := b.run(t, b.args(append(key, b.signed(t, b.trusted, 1)...)...)); result.Code != CodeFailed {
		t.Errorf("a container that does not start gave %+v", result)
	}
}

func TestDeployTargetsThatCannotDoEverything(t *testing.T) {
	b := newBench(t)
	key := []string{keyFlag, filepath.Join(b.dir, "cosign.pub")}
	broken := errors.New("broken")
	shapes := map[string]limited{
		"no-estimate": {estimate: broken}, "no-location": {location: broken}, "no-environment": {attach: broken},
	}
	for name, shape := range shapes {
		accessible := shape
		b.deps.Targets[name] = func(Options) (drivers.Driver, error) { return grants{accessible}, nil }
	}
	for _, args := range [][]string{
		{targetFlag, "no-estimate", estimate},
		{targetFlag, "no-location", estimate},
		{targetFlag, "no-environment", estimate},
	} {
		if result, code, _ := b.run(t, b.args(append(key, args...)...)); code != exitRefused || result.Code == "" {
			t.Errorf("%v gave %d %+v, want a named refusal", args, code, result)
		}
	}
	b.deps.Engine = noEngine
	if result, _, _ := b.run(t, b.args(append(key, estimate)...)); result.Code != CodeNoEngine {
		t.Errorf("a build with no engine gave %+v", result)
	}
}

type grants struct{ limited }

func (grants) VerifyAccess(context.Context, drivers.Credentials) (drivers.Access, error) {
	return drivers.Access{Missing: []string{"controls"}}, nil
}

// @obligation AC-59
func TestDeployNeverShowsASecret(t *testing.T) {
	t.Setenv("BAORI_TEST_SECRET", secretValue)
	b := newBench(t)
	key := []string{keyFlag, filepath.Join(b.dir, "cosign.pub")}
	runs := [][]string{
		append(key, b.signed(t, b.trusted, 1)...), append(key, b.signed(t, b.other, 2)...),
		append(key, estimate),
	}
	for _, args := range runs {
		if _, _, seen := b.run(t, b.args(args...)); strings.Contains(seen, secretValue) {
			t.Errorf("a secret value reached the output of %v: %q", args, seen)
		}
	}
	state, err := os.ReadFile(filepath.Join(b.dir, "state.json"))
	if err != nil || bytes.Contains(state, []byte(secretValue)) {
		t.Errorf("the deploy state holds a secret value (%v)", err)
	}
}

func TestAnUnnamedFailureStillNamesAStep(t *testing.T) {
	var out bytes.Buffer
	if code := failed(&out, errors.New("lost")); code != exitRefused || !strings.Contains(out.String(), CodeFailed) {
		t.Errorf("an unnamed failure printed %q", out.String())
	}
	if got := refuse(StepDeploy, CodeFailed, rerun, errors.New("lost")).Error(); got != "lost" {
		t.Errorf("a refusal reads %q", got)
	}
}

// @obligation AC-33
// Covers AC-33
func TestAC33ASignatureThatIsNoBundleAndNoSignatureIsNamedUnreadableNotAWrongKey(t *testing.T) {
	b := newBench(t)
	good := b.signed(t, b.trusted, 1)
	args := append([]string{keyFlag, filepath.Join(b.dir, "cosign.pub")}, good[:4]...)
	args = append(args, "--signature", b.file(t, "unreadable", []byte(`{"messageSignature":{}}`)))
	result, code, _ := b.run(t, b.args(args...))
	if code != exitRefused || result.Code != CodeSignatureUnreadable || result.Step != StepImage {
		t.Fatalf("got %d %+v, want refused at the image step with %s", code, result, CodeSignatureUnreadable)
	}
}

// @obligation AC-38
// Covers AC-38
func TestAC38AnAWSEstimateLineSaysUSEast1ListPricesAndShowsTwoDecimals(t *testing.T) {
	out := estimateOf(drivers.Estimate{
		Label: drivers.EstimateLabel, Currency: "USD", Monthly: 3.6,
		Basis: []string{"x86 Lambda list prices in us-east-1 on 21 November 2026"},
	})
	want := "estimate: 3.60 USD a month; x86 Lambda list prices in us-east-1 on 21 November 2026 (estimate)"
	if out.Line != want || out.Monthly != 3.6 {
		t.Fatalf("the estimate prints %q with %v", out.Line, out.Monthly)
	}
	labelledEverywhere(t, out.Line)
	if bare := estimateOf(drivers.Estimate{Label: drivers.EstimateLabel, Currency: "USD"}); bare.Line !=
		"estimate: 0.00 USD a month (estimate)" {
		t.Fatalf("an estimate with no basis prints %q", bare.Line)
	}
}
