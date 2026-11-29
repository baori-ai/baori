package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
)

// The names of the three cloud targets beside AWS.
const (
	TargetAzure        = "azure"
	TargetGCP          = "gcp"
	TargetDigitalOcean = "digitalocean"
)

// The settings that name the customer repository of the GCP and DigitalOcean targets: the agent image is pushed there
// and the base image is read from there, as BAORI_AWS_BASE_IMAGE does on AWS and BAORI_AZURE_BASE_IMAGE on Azure.
const (
	KeyGCPBaseImage          = "BAORI_GCP_BASE_IMAGE"
	KeyDigitalOceanBaseImage = "BAORI_DIGITALOCEAN_BASE_IMAGE"
)

// cloud is what deploy knows of one cloud target beyond its driver: the setting that names the customer repository,
// the credential keys read under the credentials prefix, the credential key the account defaults to, and what the
// account is when --account must be given. AWS reads its own credential sources, so it lists no keys.
type cloud struct {
	baseKey string
	keys    []string
	account string
	needs   string
}

// cloudOf gives the cloud a target is, and false for a target that runs no agent image: --push, --image and
// --rollback-kept go with the clouds only.
func cloudOf(target string) (cloud, bool) {
	switch target {
	case awsdriver.Target:
		return cloud{baseKey: awsdriver.KeyBaseImage}, true
	case TargetAzure:
		return cloud{
			baseKey: azure.KeyBaseImage, account: azure.KeySubscription, needs: "the Azure subscription id",
			keys: []string{azure.KeyTenant, azure.KeyClient, azure.KeySecret, azure.KeySubscription},
		}, true
	case TargetGCP:
		return cloud{baseKey: KeyGCPBaseImage, keys: []string{gcp.KeyEnv}, needs: "the Google Cloud project id"}, true
	case TargetDigitalOcean:
		return cloud{baseKey: KeyDigitalOceanBaseImage, keys: []string{digitalocean.TokenKey}}, true
	}
	return cloud{}, false
}

// baseKeyOf is the setting that names the target's customer repository, empty for the server.
func baseKeyOf(target string) string {
	known, _ := cloudOf(target)
	return known.baseKey
}

// prefixOf is the prefix the credentials source reads keys under: none for env, PREFIX for env:PREFIX. It says false
// for any other source, which the driver refuses itself.
func prefixOf(source string) (string, bool) {
	if source == "" || source == "env" {
		return "", true
	}
	prefix, found := strings.CutPrefix(source, "env:")
	return prefix, found && prefix != ""
}

// errMissingSetting says a credential or location setting is not given.
var errMissingSetting = errors.New("a setting deploy needs is not given")

func missingSetting(target, setting, recovery string) *refusal {
	return refuse(StepReach, CodeAccess, recovery, fmt.Errorf("%w: the %s target needs %s", errMissingSetting,
		target, setting))
}

// ready checks, before the driver is built and before any cloud call, that every credential key of the cloud is set
// under the credentials prefix and that the location is named: the region, and the account where the cloud names
// resources by it. A refusal names exactly the setting to add. The account defaults to its credential key.
func ready(f Flags, env func(string) string) (Flags, error) {
	target, known := cloudOf(f.Target)
	prefix, readable := prefixOf(f.Credentials)
	if !known || len(target.keys) == 0 || !readable {
		return f, nil
	}
	for _, key := range target.keys {
		if strings.TrimSpace(env(prefix+key)) == "" {
			return f, missingSetting(f.Target, "the setting "+prefix+key,
				"Set "+prefix+key+" in the environment deploy runs in, then run deploy again.")
		}
	}
	if f.Account == "" && target.account != "" {
		f.Account = strings.TrimSpace(env(prefix + target.account))
	}
	return f, located(f, target)
}

// located refuses a deploy whose location is not named: no account where the cloud needs one, or no region.
func located(f Flags, target cloud) error {
	if f.Account == "" && target.needs != "" {
		return missingSetting(f.Target, "--account, "+target.needs,
			"Give --account with "+target.needs+", then run deploy again.")
	}
	if f.Region == "" {
		return missingSetting(f.Target, "--region", "Give --region with the "+f.Target+
			" region to deploy in, then run deploy again.")
	}
	return nil
}

// baseOf is the base image a cloud driver holds from attach on: the image being installed, by digest, or else the
// setting that names it.
func baseOf(o Options, key string) string {
	if o.Image.Repository != "" {
		return o.Image.Repository + "@" + o.Image.Digest
	}
	return envOf(o)(key)
}

// envOrOS is env, or the process environment when none is given.
func envOrOS(env func(string) string) func(string) string { return envOf(Options{Env: env}) }

func credentialsOf(o Options) drivers.Credentials {
	return drivers.Credentials{Source: o.Flags.Credentials}
}

// azureTarget is the Azure driver, with the customer's service principal read under the credentials prefix.
func azureTarget(o Options) (drivers.Driver, error) {
	return azure.New(azure.Config{
		Env: envOf(o), Credentials: credentialsOf(o), Key: o.Key, BaseImage: baseOf(o, azure.KeyBaseImage), Log: o.Log,
	})
}

// gcpTarget is the Google Cloud driver, with the customer's service-account key read under the credentials prefix and
// --account as the project.
func gcpTarget(o Options) (drivers.Driver, error) {
	return gcp.New(gcp.Config{
		Env: envOf(o), Credentials: credentialsOf(o), Project: o.Flags.Account, Key: o.Key,
		BaseImage: baseOf(o, KeyGCPBaseImage),
	})
}

// digitalOceanTarget is the DigitalOcean driver, with the customer's token read under the credentials prefix.
func digitalOceanTarget(o Options) (drivers.Driver, error) {
	return digitalocean.New(digitalocean.Config{
		Env: envOf(o), Credentials: credentialsOf(o), Key: o.Key, BaseImage: baseOf(o, KeyDigitalOceanBaseImage),
		Log: o.Log,
	})
}
