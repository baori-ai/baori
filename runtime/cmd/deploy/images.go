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
		location, err := driver.CreateLocation(ctx, drivers.Location{
			Account: o.Flags.Account, Region: o.Flags.Region, Tags: map[string]string{"baori.company": o.Flags.Company},
		})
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
	if err := granted(ctx, target, o, repository); err != nil {
		return Result{}, err
	}
	pushed, err := agentimage.Push(ctx, localEngine(env), refOf(runtime), o.Flags.Push, repository,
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
