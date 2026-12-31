package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const rerun = "Run the same command again: a rerun is safe and repeats nothing that already took."

// TrustPolicyKey is the runtime setting that names the first trust policy's digest. Deploy sets it once.
const TrustPolicyKey = "BAORI_TRUST_POLICY_DIGEST"

// connectorSuffix names the connector's environment beside the runtime's on the server.
const connectorSuffix = "-connector"

// fatal tells the needs without which a deploy cannot go on. A removal and the image report
// install nothing, so they need no image key.
func fatal(missing string, installsNothing bool) bool {
	return missing == "container engine" || (missing == "trusted image key" && !installsNothing)
}

// installation is one pinned image and the environment it is installed into. key, when set, is the key the target
// checks the image with in place of Baori's release key: the customer's --image-key for an agent image.
type installation struct {
	image       drivers.ImageRef
	environment string
	key         cryptojob.PublicKey
}

// pinned checks the pin and gives what to install: the runtime, and on every target the connector beside it, which
// serves the policy road. Both pass the same pin and signature check. Nothing is installed when either fails.
// With --image the runtime's place is taken by the signed agent image, checked against the pin before anything is
// reached, so a refused agent image creates no function.
func pinned(f Flags, env func(string) string, key cryptojob.PublicKey) ([]installation, error) {
	pin, err := targetPin(f, env)
	if err != nil {
		return nil, err
	}
	runtime, err := pin.Runtime.check(key)
	if err != nil {
		return nil, err
	}
	connector, err := pin.Connector.check(key)
	if err != nil {
		return nil, err
	}
	first := installation{image: runtime, environment: f.Environment}
	if f.Image != "" {
		if first, err = agentInstall(f, env, runtime); err != nil {
			return nil, err
		}
	}
	if !withConnector(f.Target) {
		return []installation{first}, nil
	}
	return []installation{first, {image: connector, environment: f.Environment + connectorSuffix}}, nil
}

// withConnector says whether the target installs the connector beside the runtime: the server and AWS do. Azure,
// Google Cloud and DigitalOcean run the agent image alone, since a second environment there is a second database.
func withConnector(target string) bool {
	return target == "server" || target == awsdriver.Target
}

// targetPin reads the pin for the target: --push and --image are for the cloud targets only, and on a cloud a digest
// the base image setting names must be the pinned runtime's.
func targetPin(f Flags, env func(string) string) (Pin, error) {
	if err := cloudOnly(f); err != nil {
		return Pin{}, err
	}
	pin, err := readPin(env)
	if err != nil || baseKeyOf(f.Target) == "" {
		return pin, err
	}
	return pin, pin.Runtime.matches(env(baseKeyOf(f.Target)))
}

// cloudOnly refuses an agent image step on a target that runs no agent image.
func cloudOnly(f Flags) error {
	if (f.Push != "" || f.Image != "" || f.RollbackKept) && baseKeyOf(f.Target) == "" {
		return refuse(StepFlags, CodeBadFlag, "Give --push, --image and --rollback-kept with --target aws, azure, "+
			"gcp or digitalocean only.", errors.New("--push, --image and --rollback-kept are agent image steps of a "+
			"cloud target"))
	}
	return nil
}

// settingsOf is the one setting deploy gives the runtime: the first policy's digest, when given. The driver keeps a
// setting already set, so a rerun never changes it.
func settingsOf(f Flags) map[string]string {
	if f.FirstPolicyDigest == "" {
		return nil
	}
	return map[string]string{TrustPolicyKey: f.FirstPolicyDigest}
}

// allowed gives the target's driver once its access check passes. It creates and attaches nothing.
func allowed(ctx context.Context, target Target, o Options) (drivers.Driver, error) {
	driver, err := target(o)
	if errors.Is(err, errNoEngine) {
		return nil, refuse(StepReach, CodeNoEngine, "Use a deploy command built with the "+
			"container engine, or start the runtime with docker compose.", err)
	}
	if err != nil {
		return nil, refuse(StepReach, CodeAccess, rerun, err)
	}
	access, err := driver.VerifyAccess(ctx, drivers.Credentials{Source: o.Flags.Credentials})
	if err != nil {
		return nil, refuse(StepReach, CodeAccess, rerun, err)
	}
	for _, missing := range access.Missing {
		if fatal(missing, o.Flags.standing()) {
			return nil, refuse(StepReach, CodeAccess, "Give the deploy command what is "+
				"missing, then run it again.", fmt.Errorf("missing: %s", strings.Join(access.Missing, ", ")))
		}
	}
	return driver, nil
}

// reach attaches the environment once the access, its owner and what ready asks allow it; ready is nil for no question.
func reach(ctx context.Context, target Target, o Options, name string,
	settings map[string]string, ready func(drivers.Driver) error,
) (drivers.Driver, drivers.EnvironmentRef, error) {
	driver, err := allowed(ctx, target, o)
	if err != nil {
		return nil, drivers.EnvironmentRef{}, err
	}
	if err := checkOwner(ctx, driver, o.Flags, name); err != nil {
		return nil, drivers.EnvironmentRef{}, err
	}
	if ready != nil {
		if err := ready(driver); err != nil {
			return nil, drivers.EnvironmentRef{}, err
		}
	}
	location, err := driver.CreateLocation(ctx, locationOf(o.Flags))
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeFailed, rerun, err)
	}
	asked := environmentOf(o.Flags, name)
	asked.Settings = settings
	environment, err := driver.AttachEnvironment(ctx, location, asked)
	if err != nil {
		return nil, drivers.EnvironmentRef{}, ownerRefusal(err)
	}
	return driver, environment, nil
}

// install installs or updates the runtime, then the connector beside it. Installing the running digest again changes
// nothing, so a rerun after a failed connector install does not install the runtime again.
// --print-pin and --push stop at their own step and install nothing.
func install(ctx context.Context, target Target, o Options, installs []installation) (Result, error) {
	switch {
	case o.Flags.PrintPin:
		return printPin(ctx, target, o, installs[0].image)
	case o.Flags.Push != "":
		return pushAgent(ctx, target, o, installs[0].image)
	}
	result := Result{OK: true, Step: StepDeploy}
	releaseKey := o.Key
	for i, one := range installs {
		o.Image, o.Key = one.image, releaseKey
		if one.key.ID != "" {
			o.Key = one.key
		}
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
	driver, environment, err := reach(ctx, target, o, one.environment, settingsOf(o.Flags),
		func(driver drivers.Driver) error {
			if connector {
				return nil
			}
			return roomFor(ctx, driver, o.Flags, one.image.Digest)
		})
	if err != nil {
		return drivers.Release{}, err
	}
	if installer, ok := driver.(connectorInstaller); ok && connector {
		return installer.InstallConnector(ctx, environment, one.image)
	}
	release, err := driver.Deploy(ctx, environment, one.image)
	if err != nil {
		return drivers.Release{}, limitRefusal(err)
	}
	return release, nil
}

// roomFor asks a driver that limits its older releases whether the environment may take one more, before the first
// change: a push, a location or an attach.
func roomFor(ctx context.Context, driver drivers.Driver, f Flags, digest string) error {
	checker, ok := driver.(drivers.RoomChecker)
	if !ok {
		return nil
	}
	if err := checker.DeployRoom(ctx, locationOf(f), environmentOf(f, f.Environment), digest); err != nil {
		return limitRefusal(err)
	}
	return nil
}

// limitRefusal is the refusal of a deploy that failed, with what to do when too many older releases have waiting runs.
func limitRefusal(err error) error {
	if errors.As(err, new(*drivers.PinLimitError)) {
		return refuse(StepDeploy, chain.CodeGatePinLimit, "Nothing was deployed. Let the runs of one "+
			"older release finish, or end them in the console, then run the command again. A location gate can also "+
			"keep or cancel them with pinned_runs.choose.", err)
	}
	return refuse(StepDeploy, CodeFailed, rerun, err)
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

// estimateCost checks the access and prints the target's cost estimate. It creates, attaches and installs nothing, so
// it names no environment to the driver.
func estimateCost(ctx context.Context, target Target, o Options) (Result, error) {
	driver, err := allowed(ctx, target, o)
	if err != nil {
		return Result{}, err
	}
	estimate, err := driver.EstimateCost(ctx, drivers.EnvironmentRef{}, drivers.Scaling{
		Lanes: o.Flags.Lanes, Reserved: o.Flags.Reserved, MemoryMB: o.Flags.MemoryMB,
	})
	if err != nil {
		return Result{}, refuse(StepDeploy, CodeFailed, rerun, err)
	}
	return Result{OK: true, Step: "estimate", Estimate: estimateOf(estimate)}, nil
}

// StepRemove is the explicit removal of one environment.
const StepRemove = "remove the environment"

// CodeRemoveUnsupported names a target that cannot remove an environment for good yet.
const CodeRemoveUnsupported = "deploy-remove-unsupported"

// CodeNoEnvironment refuses to remove an environment that is not there.
const CodeNoEnvironment = "deploy-environment-not-found"

// forgetter is a driver that removes an environment for good, keeping its data, as the server driver does.
type forgetter interface {
	Forget(context.Context, drivers.EnvironmentRef) (drivers.Removed, error)
}

// finder is a driver that finds an environment without attaching it, as the AWS driver does: it keeps no record of its
// own, so its Remove is for good. RemoveConnector takes away the connector beside the runtime, which holds no run.
type finder interface {
	FindEnvironment(context.Context, drivers.Location, drivers.Environment) (drivers.EnvironmentRef, bool, error)
	RemoveConnector(context.Context, drivers.EnvironmentRef) (drivers.Removed, error)
}

// remove takes one environment away: its runtime and its connector stop and their records and settings go, so the
// state names it no more. Its data is kept and listed, never deleted. Every other environment is untouched.
func remove(ctx context.Context, target Target, o Options) (Result, error) {
	driver, err := allowed(ctx, target, o)
	if err != nil {
		return Result{}, err
	}
	result := Result{OK: true, Step: StepRemove}
	if found, ok := driver.(finder); ok {
		err = removeFound(ctx, driver, found, o.Flags, &result)
	} else {
		err = removeKnown(ctx, target, o, &result)
	}
	if err != nil {
		return Result{}, err
	}
	if len(result.KeptData) > 0 {
		result.Message = "Removed " + o.Flags.Environment + ". Its data is kept: " + strings.Join(result.KeptData, ", ") +
			". Delete it yourself only when you no longer need it."
	}
	return result, nil
}

// removeKnown removes an environment of a target that keeps its own record of it.
func removeKnown(ctx context.Context, target Target, o Options, result *Result) error {
	for _, name := range []string{o.Flags.Environment, o.Flags.Environment + connectorSuffix} {
		driver, environment, err := reach(ctx, target, o, name, nil, nil)
		if err != nil {
			return err
		}
		gone, ok := driver.(forgetter)
		if !ok {
			return refuse(StepRemove, CodeRemoveUnsupported, "Remove this environment in the target's own "+
				"console; deploy removes environments on a server and on AWS only.", errors.New("this target cannot "+
				"remove an environment for good"))
		}
		removed, err := gone.Forget(ctx, environment)
		if err != nil {
			return refuse(StepRemove, CodeFailed, rerun, err)
		}
		result.keep(removed.KeptData)
	}
	return nil
}

// removeFound removes an environment and the connector beside it, each only when it is there, and attaches nothing. An
// environment that is not there at all is refused, so a wrong name is never answered as removed.
func removeFound(ctx context.Context, driver drivers.Driver, found finder, f Flags, result *Result) error {
	seen := false
	for _, one := range []struct {
		name string
		take func(context.Context, drivers.EnvironmentRef) (drivers.Removed, error)
	}{{f.Environment, driver.Remove}, {f.Environment + connectorSuffix, found.RemoveConnector}} {
		environment, there, err := found.FindEnvironment(ctx, locationOf(f), environmentOf(f, one.name))
		if err != nil {
			return ownerRefusal(err)
		}
		if !there {
			continue
		}
		seen = true
		removed, err := one.take(ctx, environment)
		if err != nil {
			return removalRefusal(err)
		}
		result.keep(removed.KeptData)
	}
	if !seen {
		return refuse(StepRemove, CodeNoEnvironment, "Check --environment, --account, --region and --application, then "+
			"run the command again.", errors.New("there is no environment "+f.Environment+" here"))
	}
	return nil
}

// removalRefusal is the refusal of a removal that failed: runs that are not finished are named by count and age.
func removalRefusal(err error) error {
	if waiting := (*drivers.RunsWaitingError)(nil); errors.As(err, &waiting) {
		return refuse(StepRemove, chain.CodeGateRunsWaiting, "Let these runs finish, or end each one in the console, "+
			"then run the command again. There is no way to force it.", err)
	}
	return refuse(StepRemove, CodeFailed, rerun, err)
}
