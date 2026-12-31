package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	dockerengine "github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// registryLoginFor is how long a DigitalOcean push login lasts: long enough for one push, and never stored.
const registryLoginFor = time.Hour

// ErrOtherRegistry refuses a push whose customer repository is not in the registry the cloud's login signs in to.
var ErrOtherRegistry = errors.New("the customer repository is not in the registry the target's push login is for")

// errNoLogin says a driver gives no registry login, which only a target outside the three clouds would be.
var errNoLogin = errors.New("this target gives no registry login")

// The registry logins of the three clouds. Each is the driver's own; deploy only reads them in memory.
type (
	azureLogin interface {
		RegistryLogin(context.Context, drivers.LocationRef) (azure.Login, error)
	}
	gcpLogin interface {
		RegistryLogin(context.Context, string) (gcp.RegistryAuth, error)
	}
	digitalOceanLogin interface {
		RegistryLogin(context.Context, time.Duration) (digitalocean.Login, error)
	}
)

// registryLogin asks the cloud's driver for the push login of the location and gives it in the form the Docker
// Engine API takes in X-Registry-Auth. It stays in memory: no Docker config file is written, and it is never printed,
// logged or put in an error.
func registryLogin(ctx context.Context, driver drivers.Driver, location drivers.LocationRef, region string,
) (dockerengine.RegistryAuth, error) {
	switch login := driver.(type) {
	case azureLogin:
		got, err := login.RegistryLogin(ctx, location)
		return dockerengine.RegistryAuth{
			Username: got.Username, Password: got.Refresh.Value, ServerAddress: got.Server,
		}, err
	case gcpLogin:
		got, err := login.RegistryLogin(ctx, region)
		return dockerengine.RegistryAuth{Username: got.User, Password: got.Password(), ServerAddress: got.Host}, err
	case digitalOceanLogin:
		got, err := login.RegistryLogin(ctx, registryLoginFor)
		return dockerengine.RegistryAuth{
			Username: got.Username, Password: got.Password.Value, ServerAddress: got.Host,
		}, err
	}
	return dockerengine.RegistryAuth{}, errNoLogin
}

// cloudLogin is the Login a push to the customer repository signs in with: the location is made first, which is safe
// to repeat, so the cloud's registry exists, then the driver gives the login. A repository outside that registry is
// refused before anything is pushed.
func cloudLogin(target Target, o Options, repository string) agentimage.Login {
	return func(ctx context.Context) (dockerengine.RegistryAuth, error) {
		driver, err := target(o)
		if err != nil {
			return dockerengine.RegistryAuth{}, err
		}
		location, err := driver.CreateLocation(ctx, locationOf(o.Flags))
		if err != nil {
			return dockerengine.RegistryAuth{}, err
		}
		auth, err := registryLogin(ctx, driver, location, o.Flags.Region)
		if err != nil {
			return dockerengine.RegistryAuth{}, err
		}
		if !strings.HasPrefix(repository, auth.ServerAddress+"/") {
			return dockerengine.RegistryAuth{}, fmt.Errorf("%w: give a repository in %s", ErrOtherRegistry,
				auth.ServerAddress)
		}
		return auth, nil
	}
}

// loginOf is the push login of the target: ECR's token on AWS, the cloud driver's login on the other three.
func loginOf(target Target, o Options, repository string) agentimage.Login {
	if o.Flags.Target == awsdriver.Target {
		env := envOf(o)
		return agentimage.ECRLogin(env, o.Flags.Credentials, agentimage.RegionOf(repository, o.Flags.Region))
	}
	return cloudLogin(target, o, repository)
}

// nameRepo is the recovery of a push with no customer repository: it names the target's own setting.
func nameRepo(target string) string {
	return "Set " + baseKeyOf(target) + " to your " + target + " registry repository, then run deploy again."
}

// pushAgent proves the local agent image is built FROM the pinned runtime by layer prefix, then pushes it to the
// customer repository through the Docker Engine API with the registry login held in memory, and prints the pushed
// repository@sha256.
func pushAgent(ctx context.Context, target Target, o Options, runtime drivers.ImageRef) (Result, error) {
	env := envOf(o)
	named := env(baseKeyOf(o.Flags.Target))
	if named == "" {
		return Result{}, refuse(StepPush, CodeBadFlag, nameRepo(o.Flags.Target), agentimage.ErrNoRepository)
	}
	repository, _, err := agentimage.Repository(named)
	if err != nil {
		return Result{}, refuse(StepPush, CodeBadFlag, nameRepo(o.Flags.Target), err)
	}
	driver, err := granted(ctx, target, o, repository)
	if err != nil {
		return Result{}, err
	}
	engine := localEngine(env)
	digest, _ := engine.PushedAs(ctx, o.Flags.Push, repository)
	if err := roomFor(ctx, driver, o.Flags, digest); err != nil {
		return Result{}, err
	}
	pushed, err := agentimage.Push(ctx, engine, refOf(runtime), o.Flags.Push, repository,
		loginOf(target, o, repository))
	switch {
	case errors.Is(err, agentimage.ErrNotFrom) || errors.Is(err, agentimage.ErrNoRuntimeLayers):
		return Result{}, refuse(StepPush, chain.CodeDeployPinMismatch, rebuildAgent, err)
	case errors.Is(err, ErrOtherRegistry):
		return Result{}, refuse(StepPush, CodeBadFlag, nameRepo(o.Flags.Target), err)
	case err != nil:
		return Result{}, refuse(StepPush, CodeFailed, rerun, err)
	}
	return Result{OK: true, Step: StepPush, Pushed: pushed}, nil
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
// image is never built or pushed for an environment the deploy would be refused. It gives the driver it asked.
func granted(ctx context.Context, target Target, o Options, repository string) (drivers.Driver, error) {
	driver, err := target(o)
	if err != nil {
		return nil, refuse(StepReach, CodeAccess, rerun, err)
	}
	access, err := driver.VerifyAccess(ctx, drivers.Credentials{Source: o.Flags.Credentials})
	if err != nil {
		return nil, refuse(StepReach, CodeAccess, rerun, err)
	}
	if len(access.Missing) == 0 {
		return driver, checkOwner(ctx, driver, o.Flags, o.Flags.Environment)
	}
	recovery := "Grant the missing rights named in docs/drivers/" + o.Flags.Target + ".md, then run deploy again."
	if policy := agentimage.GrantPolicy(o.Flags.Account, repository); policy != "" {
		recovery = "Grant the missing rights with this scoped policy, putting your deployer's role in place of " +
			agentimage.DeployerPlaceholder + ", then run deploy again: " + policy
	}
	return nil, refuse(StepReach, CodeAccess, recovery,
		fmt.Errorf("the deploy credentials are missing %s", strings.Join(access.Missing, ", ")))
}

// printPin prints the runtime pin the release key checked, after the access check on a cloud target, and changes
// nothing. Beside it is the release-signed pin bundle, which baori deploy keeps in the release record.
func printPin(ctx context.Context, target Target, o Options, runtime drivers.ImageRef) (Result, error) {
	if key := baseKeyOf(o.Flags.Target); key != "" {
		repository, _, _ := agentimage.Repository(envOf(o)(key))
		if _, err := granted(ctx, target, o, repository); err != nil {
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

// StepImages is the report of which images are still needed.
const StepImages = "read which images are needed"

// approvedUnread is the --approved of a caller that could not read the approved releases.
const approvedUnread = "unread"

func (f Flags) standing() bool { return f.Remove || f.Images }

// standing does a step on an environment that is there: its removal, or the report of its images.
func standing(ctx context.Context, target Target, o Options) (Result, error) {
	if o.Flags.Images {
		return reportImages(ctx, target, o)
	}
	return remove(ctx, target, o)
}

// CodeImagesUnsupported names a target that cannot say which images are needed.
const CodeImagesUnsupported = "deploy-images-unsupported"

// ImageOut is one image of the report: its digest and what needs it, empty when it is safe to delete.
type ImageOut struct {
	Digest string `json:"digest"`
	Needed string `json:"needed_by"`
}

// approvedOf reads the image digests of the approved releases, nil when the caller could not read them.
func approvedOf(f Flags) []string {
	if f.Approved == approvedUnread {
		return nil
	}
	return append([]string{}, strings.FieldsFunc(f.Approved, func(r rune) bool { return r == ',' })...)
}

// reportImages says which images of the environment are needed and by what. It attaches, changes and deletes nothing.
func reportImages(ctx context.Context, target Target, o Options) (Result, error) {
	driver, err := allowed(ctx, target, o)
	if err != nil {
		return Result{}, err
	}
	found, finds := driver.(finder)
	reporter, reports := driver.(drivers.ImageReporter)
	if !finds || !reports {
		return Result{}, refuse(StepImages, CodeImagesUnsupported, "Give --images with --target aws only.",
			errors.New("this target cannot say which images are needed"))
	}
	environment, there, err := found.FindEnvironment(ctx, locationOf(o.Flags), environmentOf(o.Flags, o.Flags.Environment))
	if err != nil {
		return Result{}, ownerRefusal(err)
	}
	if !there {
		return Result{}, refuse(StepImages, CodeNoEnvironment, "Check --environment, --account, --region and "+
			"--application, then run the command again.", errors.New("there is no environment "+o.Flags.Environment+" here"))
	}
	images, err := reporter.Images(ctx, environment, approvedOf(o.Flags))
	if err != nil {
		return Result{}, refuse(StepImages, CodeFailed, rerun, err)
	}
	result := Result{OK: true, Step: StepImages, Images: []ImageOut{}}
	for _, one := range images {
		result.Images = append(result.Images, ImageOut(one))
	}
	return result, nil
}
