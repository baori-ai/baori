package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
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

// fatal tells the needs without which a deploy cannot go on. A removal installs nothing, so it needs no image key.
func fatal(missing string, removing bool) bool {
	return missing == "container engine" || (missing == "trusted image key" && !removing)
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
		if fatal(missing, o.Flags.Remove) {
			return nil, refuse(StepReach, CodeAccess, "Give the deploy command what is "+
				"missing, then run it again.", fmt.Errorf("missing: %s", strings.Join(access.Missing, ", ")))
		}
	}
	return driver, nil
}

func reach(ctx context.Context, target Target, o Options, name string,
	settings map[string]string,
) (drivers.Driver, drivers.EnvironmentRef, error) {
	driver, err := allowed(ctx, target, o)
	if err != nil {
		return nil, drivers.EnvironmentRef{}, err
	}
	if err := checkOwner(ctx, driver, o.Flags, name); err != nil {
		return nil, drivers.EnvironmentRef{}, err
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

// The agent image steps of a cloud target, named in every refusal.
const (
	StepPrintPin = "print the runtime pin"
	StepPush     = "push the agent image"
	StepImage    = "check the agent image"
)

const (
	rebuildAgent = "Build the agent image FROM the runtime deploy --print-pin prints, then push it again."
	resignAgent  = "Build, push and sign the agent image again with baori deploy, then deploy it."
)

func refOf(image drivers.ImageRef) string { return image.Repository + "@" + image.Digest }

// agentInstall reads and checks the signed agent image of --image: its signature verifies under --image-key, the
// runtime digest its payload binds equals the pin the release key checked, and it is in the customer repository the
// target's base image setting names. No local engine is read, so it deploys from any machine.
func agentInstall(f Flags, env func(string) string, runtime drivers.ImageRef) (installation, error) {
	repository := ""
	if named := env(baseKeyOf(f.Target)); named != "" {
		repository, _, _ = agentimage.Repository(named)
	}
	signed, err := agentimage.Read(f.Image, agentimage.Files{
		Payload: f.ImagePayload, Signature: f.ImageSignature, Key: f.ImageKey,
	})
	if err != nil {
		return installation{}, refuse(StepImage, CodeKeyUnreadable, "Give readable --image-payload, "+
			"--image-signature and --image-key files, then run deploy again.", err)
	}
	if err := agentimage.Check(signed, runtime.Digest, repository); err != nil {
		return installation{}, refuse(StepImage, chain.CodeDeployPinMismatch, resignAgent, err)
	}
	return installation{image: signed.Image, environment: f.Environment, key: signed.Key}, nil
}

// granted runs the target's access check before any build or push and refuses while a right is missing, naming
// each one and printing the scoped policy that grants them. With every right it checks whose the environment is, so an
// image is never built or pushed for an environment the deploy would be refused.
func granted(ctx context.Context, target Target, o Options, repository string) error {
	driver, err := target(o)
	if err != nil {
		return refuse(StepReach, CodeAccess, rerun, err)
	}
	access, err := driver.VerifyAccess(ctx, drivers.Credentials{Source: o.Flags.Credentials})
	if err != nil {
		return refuse(StepReach, CodeAccess, rerun, err)
	}
	if len(access.Missing) == 0 {
		return checkOwner(ctx, driver, o.Flags, o.Flags.Environment)
	}
	recovery := "Grant the missing rights named in docs/drivers/" + o.Flags.Target + ".md, then run deploy again."
	if policy := agentimage.GrantPolicy(o.Flags.Account, repository); policy != "" {
		recovery = "Grant the missing rights with this scoped policy, putting your deployer's role in place of " +
			agentimage.DeployerPlaceholder + ", then run deploy again: " + policy
	}
	return refuse(StepReach, CodeAccess, recovery,
		fmt.Errorf("the deploy credentials are missing %s", strings.Join(access.Missing, ", ")))
}

// printPin prints the runtime pin the release key checked, after the access check on a cloud target, and changes
// nothing. Beside it is the release-signed pin bundle, which baori deploy keeps in the release record.
func printPin(ctx context.Context, target Target, o Options, runtime drivers.ImageRef) (Result, error) {
	if key := baseKeyOf(o.Flags.Target); key != "" {
		repository, _, _ := agentimage.Repository(envOf(o)(key))
		if err := granted(ctx, target, o, repository); err != nil {
			return Result{}, err
		}
	}
	bundle := pinnedOf(runtime)
	return Result{OK: true, Step: StepPrintPin, Pin: refOf(runtime), PinBundle: &bundle}, nil
}

// pinnedOf is a checked image in the pin's own JSON shape.
func pinnedOf(image drivers.ImageRef) PinnedImage {
	return PinnedImage{Image: refOf(image), Payload: image.Payload, Signature: image.Signature}
}

// StepRemove is the explicit removal of one environment.
const StepRemove = "remove the environment"

// CodeRemoveUnsupported names a target that cannot remove an environment for good yet.
const CodeRemoveUnsupported = "deploy-remove-unsupported"

// forgetter is a driver that removes an environment for good, keeping its data, as the server driver does.
type forgetter interface {
	Forget(context.Context, drivers.EnvironmentRef) (drivers.Removed, error)
}

// remove takes one environment away: its runtime and its connector stop and their records and settings go, so the
// state names it no more. Its data is kept and listed, never deleted. Every other environment is untouched.
func remove(ctx context.Context, target Target, o Options) (Result, error) {
	result := Result{OK: true, Step: StepRemove}
	for _, name := range []string{o.Flags.Environment, o.Flags.Environment + connectorSuffix} {
		driver, environment, err := reach(ctx, target, o, name, nil)
		if err != nil {
			return Result{}, err
		}
		gone, ok := driver.(forgetter)
		if !ok {
			return Result{}, refuse(StepRemove, CodeRemoveUnsupported, "Remove this environment in the target's own "+
				"console; deploy removes environments on a server only.", errors.New("this target cannot remove an "+
				"environment for good"))
		}
		removed, err := gone.Forget(ctx, environment)
		if err != nil {
			return Result{}, refuse(StepRemove, CodeFailed, rerun, err)
		}
		for _, item := range removed.KeptData {
			result.KeptData = append(result.KeptData, item.ID)
		}
	}
	if len(result.KeptData) > 0 {
		result.Message = "Removed " + o.Flags.Environment + ". Its data is kept: " + strings.Join(result.KeptData, ", ") +
			". Delete it yourself only when you no longer need it."
	}
	return result, nil
}
