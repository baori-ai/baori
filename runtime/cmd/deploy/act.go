package main

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

const rerun = "Run the same command again: a rerun is safe and repeats nothing that already took."

// TrustPolicyKey is the runtime setting that names the first trust policy's digest. Deploy sets it once.
const TrustPolicyKey = "BAORI_TRUST_POLICY_DIGEST"

// connectorSuffix names the connector's environment beside the runtime's on the server.
const connectorSuffix = "-connector"

// fatal tells the needs without which a deploy cannot go on. A removal installs nothing, so it needs no image key.
func fatal(missing string, removing bool) bool {
	return missing == "container engine" || (missing == "trusted image key" && !removing)
}

// installation is one pinned image and the environment it is installed into.
type installation struct {
	image       drivers.ImageRef
	environment string
}

// pinned checks the pin and gives what to install: the runtime, and on every target the connector beside it, which
// serves the policy road. Both pass the same pin and signature check. Nothing is installed when either fails.
func pinned(f Flags, env func(string) string, key *ecdsa.PublicKey) ([]installation, error) {
	pin, err := readPin(env)
	if err != nil {
		return nil, err
	}
	if f.Target == awsdriver.Target {
		if err := pin.Runtime.matches(env(awsdriver.KeyBaseImage)); err != nil {
			return nil, err
		}
	}
	runtime, err := pin.Runtime.check(key)
	if err != nil {
		return nil, err
	}
	connector, err := pin.Connector.check(key)
	if err != nil {
		return nil, err
	}
	return []installation{
		{image: runtime, environment: f.Environment},
		{image: connector, environment: f.Environment + connectorSuffix},
	}, nil
}

// settingsOf is the one setting deploy gives the runtime: the first policy's digest, when given. The driver keeps a
// setting already set, so a rerun never changes it.
func settingsOf(f Flags) map[string]string {
	if f.FirstPolicyDigest == "" {
		return nil
	}
	return map[string]string{TrustPolicyKey: f.FirstPolicyDigest}
}

func reach(ctx context.Context, target Target, o Options, name string,
	settings map[string]string,
) (drivers.Driver, drivers.EnvironmentRef, error) {
	driver, err := target(o)
	if errors.Is(err, errNoEngine) {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeNoEngine, "Use a deploy command built with the "+
			"container engine, or start the runtime with docker compose.", err)
	}
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeAccess, rerun, err)
	}
	access, err := driver.VerifyAccess(ctx, drivers.Credentials{Source: o.Flags.Credentials})
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeAccess, rerun, err)
	}
	for _, missing := range access.Missing {
		if fatal(missing, o.Flags.Remove) {
			return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeAccess, "Give the deploy command what is "+
				"missing, then run it again.", fmt.Errorf("missing: %s", strings.Join(access.Missing, ", ")))
		}
	}
	location, err := driver.CreateLocation(ctx, drivers.Location{
		Account: o.Flags.Account, Region: o.Flags.Region, Tags: map[string]string{"baori.company": o.Flags.Company},
	})
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeFailed, rerun, err)
	}
	environment, err := driver.AttachEnvironment(ctx, location, drivers.Environment{
		Name: name, Company: o.Flags.Company, Settings: settings,
	})
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeFailed, rerun, err)
	}
	return driver, environment, nil
}

// install installs or updates the runtime, then the connector beside it. Installing the running digest again changes
// nothing, so a rerun after a failed connector install does not install the runtime again.
func install(ctx context.Context, target Target, o Options, installs []installation) (Result, error) {
	result := Result{OK: true, Step: StepDeploy}
	for i, one := range installs {
		o.Image = one.image
		release, err := installOne(ctx, target, o, one, i > 0)
		if err != nil && i > 0 {
			return Result{}, connectorRefusal(result.Digest, err)
		}
		if err != nil {
			return Result{}, err
		}
		if i == 0 {
			result.Digest, result.Kept = release.Digest, release.Kept
			continue
		}
		result.Connector = release.Digest
	}
	return result, nil
}

// connectorInstaller is a driver that installs the connector itself and puts the earlier one back when it fails, as
// the AWS driver does.
type connectorInstaller interface {
	InstallConnector(context.Context, drivers.EnvironmentRef, drivers.ImageRef) (drivers.Release, error)
}

func installOne(ctx context.Context, target Target, o Options, one installation, connector bool,
) (drivers.Release, error) {
	driver, environment, err := reach(ctx, target, o, one.environment, settingsOf(o.Flags))
	if err != nil {
		return drivers.Release{}, err
	}
	if installer, ok := driver.(connectorInstaller); ok && connector {
		return installer.InstallConnector(ctx, environment, one.image)
	}
	release, err := driver.Deploy(ctx, environment, one.image)
	if err != nil {
		return drivers.Release{}, refuse(StepDeploy, CodeFailed, rerun, err)
	}
	return release, nil
}

// connectorRefusal names the connector step that failed after the runtime came up, and a retry that installs only
// the connector: the runtime's digest is already running, so the rerun leaves it as it is.
func connectorRefusal(runtime string, err error) *refusal {
	var r *refusal
	if errors.As(err, &r) {
		err = fmt.Errorf("%s failed: %w", r.step, r.err)
	}
	return refuse(StepConnector, CodeConnector, "Run the same command again: the runtime "+runtime+" is up and is "+
		"not installed again; only the connector is.", err)
}

func estimateWith(ctx context.Context, f Flags, driver drivers.Driver, environment drivers.EnvironmentRef,
) (Result, error) {
	estimate, err := driver.EstimateCost(ctx, environment, drivers.Scaling{
		Lanes: f.Lanes, Reserved: f.Reserved, MemoryMB: f.MemoryMB,
	})
	if err != nil {
		return Result{}, refuse(StepDeploy, CodeFailed, rerun, err)
	}
	return Result{OK: true, Step: "estimate", Estimate: estimateOf(estimate)}, nil
}
