package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// awsFake stands in for the AWS driver at the deploy command's seam: it checks each image with the release key as the
// driver does, records each install, and installs the connector through InstallConnector, failing it when told to.
// The driver's own connector install and rollback are proven against the AWS fakes in internal/drivers/aws/driver.
type awsFake struct {
	drivers.Driver
	mu        sync.Mutex
	installs  []string
	failsLeft int
	// there are the environments a removal finds, removed what it took away, and waiting the refusal of one.
	there   []string
	removed []string
	waiting error
	// full is the refusal of a release more, next what it was asked for, and located how often a location was made.
	full    error
	next    string
	located int
	// images is the report of what needs each image, and approved what it was asked with.
	images   []drivers.Image
	approved []string
}

func (a *awsFake) Images(_ context.Context, _ drivers.EnvironmentRef, approved []string) ([]drivers.Image, error) {
	a.approved = approved
	return a.images, a.waiting
}

func (a *awsFake) FindEnvironment(_ context.Context, l drivers.Location, e drivers.Environment) (
	drivers.EnvironmentRef, bool, error,
) {
	return drivers.EnvironmentRef{Location: drivers.LocationRef{ID: l.Account + ":" + l.Region}, ID: e.Name},
		slices.Contains(a.there, e.Name), nil
}

func (a *awsFake) Remove(_ context.Context, e drivers.EnvironmentRef) (drivers.Removed, error) {
	if a.waiting != nil {
		return drivers.Removed{}, a.waiting
	}
	a.removed = append(a.removed, e.ID)
	return drivers.Removed{KeptData: []drivers.Item{{Kind: "s3", ID: "bucket of " + e.ID}}}, nil
}

func (a *awsFake) RemoveConnector(ctx context.Context, e drivers.EnvironmentRef) (drivers.Removed, error) {
	return a.Remove(ctx, e)
}

func (a *awsFake) VerifyAccess(context.Context, drivers.Credentials) (drivers.Access, error) {
	return drivers.Access{}, nil
}

func (a *awsFake) DeployRoom(_ context.Context, _ drivers.Location, _ drivers.Environment, next string) error {
	a.next = next
	return a.full
}

func (a *awsFake) CreateLocation(context.Context, drivers.Location) (drivers.LocationRef, error) {
	a.located++
	return drivers.LocationRef{ID: "123456789012:eu-west-3"}, nil
}

func (a *awsFake) AttachEnvironment(_ context.Context, l drivers.LocationRef, e drivers.Environment,
) (drivers.EnvironmentRef, error) {
	return drivers.EnvironmentRef{Location: l, ID: e.Name}, nil
}

func (a *awsFake) record(kind string, e drivers.EnvironmentRef, image drivers.ImageRef) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.installs = append(a.installs, kind+" "+e.ID+" "+image.Repository+"@"+image.Digest)
}

func (a *awsFake) Deploy(_ context.Context, e drivers.EnvironmentRef, image drivers.ImageRef) (drivers.Release, error) {
	a.record("deploy", e, image)
	if a.waiting != nil {
		return drivers.Release{}, a.waiting
	}
	return drivers.Release{Digest: image.Digest}, nil
}

func (a *awsFake) InstallConnector(_ context.Context, e drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	a.record("connector", e, image)
	if a.failsLeft > 0 {
		a.failsLeft--
		return drivers.Release{}, errors.New("the connector's function address was refused")
	}
	return drivers.Release{Digest: image.Digest}, nil
}

func awsBench(t *testing.T) (*bench, *awsFake) {
	t.Helper()
	b := newBench(t)
	fake := &awsFake{}
	b.deps.Targets["aws"] = func(o Options) (drivers.Driver, error) {
		if o.Image.Repository == "" {
			return fake, nil
		}
		if err := imagesig.CheckImage(o.Key, o.Image.Repository, o.Image.Digest, o.Image.Payload,
			o.Image.Signature); err != nil {
			return nil, err
		}
		return fake, nil
	}
	return b, fake
}

// awsArgs is a complete --target aws argument list.
func awsArgs() []string {
	return []string{targetFlag, "aws", flagAccount, "123456789012", flagRegion, "eu-west-3", flagCredentials, "env"}
}

// @obligation AC-17 PI-04
func TestAC17AnAWSDeployInstallsTheConnectorFromTheSamePin(t *testing.T) {
	b, fake := awsBench(t)
	result, code, _ := b.run(t, awsArgs())
	want := []string{
		"deploy production " + runtimeRepo + "@" + drivertest.Digest(1),
		"connector production-connector " + connRepo + "@" + drivertest.Digest(101),
	}
	if code != 0 || result.Connector != drivertest.Digest(101) || strings.Join(fake.installs, ",") !=
		strings.Join(want, ",") {
		t.Fatalf("an AWS deploy gave %d %+v and installed %v, want %v", code, result, fake.installs, want)
	}
	pin := b.pinOf(t, b.trusted, 1)
	pin.Connector = b.pinOf(t, b.other, 1).Connector
	b.pin(t, pin)
	fake.installs = nil
	if result, _, _ := b.run(t, awsArgs()); result.Code != chain.CodeDeployPinMismatch || len(fake.installs) != 0 {
		t.Fatalf("a connector signed with another key gave %+v and installed %v", result, fake.installs)
	}
}

// @obligation AC-18
func TestAC18AFailedAWSConnectorInstallNamesItsStepAndARetry(t *testing.T) {
	b, fake := awsBench(t)
	fake.failsLeft = 1
	result, code, _ := b.run(t, awsArgs())
	if code != exitRefused || result.Step != StepConnector || result.Code != CodeConnector ||
		!strings.Contains(result.Recover, "not installed again") || !strings.Contains(result.Recover, drivertest.Digest(1)) {
		t.Fatalf("a failed connector install gave %d %+v, want the connector step and a retry", code, result)
	}
	result, code, _ = b.run(t, awsArgs())
	if code != 0 || result.Digest != drivertest.Digest(1) || result.Connector != drivertest.Digest(101) {
		t.Fatalf("the retry gave %d %+v, want the same runtime and the connector", code, result)
	}
}

// overTheLimit says whether a deploy was refused with the counts of the waiting runs and the word that nothing changed.
func overTheLimit(result Result, code int) bool {
	return code == exitRefused && result.Code == chain.CodeGatePinLimit && strings.Contains(result.Message, "14 runs") &&
		strings.Contains(result.Recover, "Nothing was deployed")
}

// sixOlder is the refusal of a driver whose guard says 14 runs wait on 6 older releases.
func sixOlder() error {
	return &drivers.PinLimitError{Releases: 6, Allowed: 5, Runs: 14, Oldest: waitingSince}
}

// @obligation AC-103
func TestAC103ADeployOverTheLimitSaysSoAndNamesTheNextStep(t *testing.T) {
	b, fake := awsBench(t)
	fake.waiting = sixOlder()
	result, code, _ := b.run(t, awsArgs())
	if !overTheLimit(result, code) || len(fake.installs) != 1 {
		t.Fatalf("AC-103 the deploy gave %d %+v and installed %v", code, result, fake.installs)
	}
}

// @obligation AC-103
func TestAC103ADeployOverTheLimitIsRefusedBeforeItPushesOrMakesOrAttachesAnything(t *testing.T) {
	b, fake := agentBench(t)
	tokens := serveECR(t, b)
	api := serveDocker(t, b, map[string][]string{
		runtimeRef(): {base1, base2}, localAgent: {base1, base2, appLayer},
	})
	fake.full = sixOlder()
	for name, step := range map[string]struct {
		more []string
		next string
	}{
		"the push":   {[]string{seamPushFlag, localAgent}, drivertest.Digest(pushedBefore)},
		"the deploy": {nil, drivertest.Digest(1)},
	} {
		result, code, _ := b.run(t, append(awsArgs(), step.more...))
		if !overTheLimit(result, code) {
			t.Errorf("AC-103 %s gave %d %+v", name, code, result)
		}
		if fake.next != step.next {
			t.Errorf("AC-103 %s asked for room for %q, want %q", name, fake.next, step.next)
		}
	}
	if len(api.seen()) != 0 || *tokens != 0 || fake.located != 0 || len(fake.attached) != 0 || len(fake.installs) != 0 {
		t.Errorf("AC-103 the refused steps did %v with %d logins, %d locations, attached %v and installed %v", api.seen(),
			*tokens, fake.located, fake.attached, fake.installs)
	}
}
