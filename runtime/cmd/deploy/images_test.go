package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
)

// agentLayers are the local engine's images: the pinned runtime, and the agent image built FROM it.
func agentLayers() map[string][]string {
	return map[string][]string{runtimeRef(): {base1, base2}, localAgent: {base1, base2, appLayer}}
}

// pushArgs serves the Docker Engine API stand-in with the runtime and the agent image built FROM it, and gives the
// --push arguments of the target.
func pushArgs(t *testing.T, b *bench, target string, more ...string) ([]string, *dockerAPI) {
	t.Helper()
	api := serveDocker(t, b, agentLayers())
	return append(cloudArgs(target, more...), "--push", localAgent), api
}

// @obligation AC-60
// TestAC60APushWithNoRepositorySettingNamesTheTargetsOwnSetting proves a push with the customer repository unset is
// refused naming the cloud's own setting, before anything is pushed, and one named by tag is refused too.
func TestAC60APushWithNoRepositorySettingNamesTheTargetsOwnSetting(t *testing.T) {
	b := newBench(t)
	newAzureFake(t, b)
	args, api := pushArgs(t, b, TargetAzure)
	b.env[azure.KeyBaseImage] = ""
	if result, code, _ := b.run(t, args); code != exitRefused || result.Step != StepPush ||
		!strings.Contains(result.Recover, "Set "+azure.KeyBaseImage) {
		t.Fatalf("AC-60 an unset repository gave %d %+v", code, result)
	}
	b.env[azure.KeyBaseImage] = "acme/agent:1"
	if result, code, _ := b.run(t, args); code != exitRefused || result.OK {
		t.Fatalf("AC-60 a repository named by tag gave %d %+v", code, result)
	}
	if len(api.seen()) != 0 {
		t.Fatalf("AC-60 a refused push reached the engine: %v", api.seen())
	}
}

// @obligation AC-60
// TestAC60APushToARepositoryOutsideTheCloudsRegistryIsRefusedBeforeAnyPush proves the push login is only sent to the
// registry it is for: a repository elsewhere is refused naming the registry, and nothing is pushed.
func TestAC60APushToARepositoryOutsideTheCloudsRegistryIsRefusedBeforeAnyPush(t *testing.T) {
	b := newBench(t)
	newDOFake(t, b)
	b.env[KeyDigitalOceanBaseImage] = "registry.example.test/acme/agent"
	args, api := pushArgs(t, b, TargetDigitalOcean)
	result, code, _ := b.run(t, args)
	if code != exitRefused || result.Step != StepPush || result.Code != CodeBadFlag ||
		!strings.Contains(result.Message, "registry.digitalocean.com") || strings.Contains(strings.Join(api.seen(), " "),
		"push") {
		t.Fatalf("AC-60 got %d %+v, calls %v", code, result, api.seen())
	}
}

// @obligation AC-60
// TestAC60APushWhoseLocationTheCloudRefusesFailsBeforeAnyPush proves a location the driver refuses ends the push
// with the cloud's reason and no image leaves the machine.
func TestAC60APushWhoseLocationTheCloudRefusesFailsBeforeAnyPush(t *testing.T) {
	b := newBench(t)
	newDOFake(t, b)
	args, api := pushArgs(t, b, TargetDigitalOcean, flagRegion, "nowhere")
	if result, code, _ := b.run(t, args); code != exitRefused || result.Code != CodeFailed ||
		strings.Contains(strings.Join(api.seen(), " "), "push") {
		t.Fatalf("AC-60 got %d %+v, calls %v", code, result, api.seen())
	}
}

// @obligation AC-60
// TestAC60ADriverWithNoRegistryLoginGivesNone proves only the three clouds' drivers give a push login.
func TestAC60ADriverWithNoRegistryLoginGivesNone(t *testing.T) {
	if _, err := registryLogin(t.Context(), &awsFake{}, drivers.LocationRef{}, ""); !errors.Is(err, errNoLogin) {
		t.Fatalf("AC-60 a driver with no login gave %v", err)
	}
	o := Options{Env: func(key string) string { return key }}
	if got := baseImageOf(o)("OTHER_SETTING"); got != "OTHER_SETTING" {
		t.Fatalf("AC-60 a setting other than the base image read %q", got)
	}
}

// @obligation AC-62
// TestAC62AMissingKeyFileOrAFailedRedeployIsRefusedNamingTheStep proves a --image-key that cannot be read is named
// before any cloud call, and a driver failure while pointing back is a failed rollback a rerun repeats.
func TestAC62AMissingKeyFileOrAFailedRedeployIsRefusedNamingTheStep(t *testing.T) {
	b, fake, customer := keptBench(t)
	args := append(awsArgs(), "--rollback-kept", "--root", b.dir, "--image-key", filepath.Join(b.dir, "absent.pub"))
	if result, _, _ := b.run(t, args); result.Code != CodeKeyUnreadable || fake.built != 0 {
		t.Fatalf("AC-62 a missing key file gave %+v", result)
	}
	b.record(t, 2, keptOne{n: 3, runtime: 1, signer: customer}, keptOne{n: 2, runtime: 1, signer: customer})
	fake.fail = errors.New("the alias could not be moved")
	if result, _, _ := b.run(t, b.rollbackArgs()); result.Code != CodeFailed || result.Step != StepRollback ||
		result.Recover != rerun {
		t.Fatalf("AC-62 a failed redeploy gave %+v", result)
	}
}
