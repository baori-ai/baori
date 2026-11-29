package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// writeLog is the list of writes a cloud fake took, method and path.
type writeLog struct {
	mu     sync.Mutex
	writes []string
}

func (l *writeLog) add(write string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.writes = append(l.writes, write)
}

func (l *writeLog) changes() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.writes)
}

// cloudFake is a cloud's API fake as the wired tests read it: the image its one environment runs, how many
// environments it holds, how many releases (deployments or revisions) the cloud has made, and how many writes it took.
type cloudFake interface {
	running() (string, int)
	releases() int
	changes() int
}

// wiredCloud is one cloud target the wired tests run through the shipped deploy wiring and the real driver.
type wiredCloud struct {
	target, repo, password string
	fake                   func(t *testing.T, b *bench) cloudFake
}

func wiredClouds() []wiredCloud {
	return []wiredCloud{
		{TargetDigitalOcean, doRepo, doPushPass, func(t *testing.T, b *bench) cloudFake {
			t.Helper()
			return newDOFake(t, b)
		}},
		{TargetGCP, gcpRepo, gcpToken, func(t *testing.T, b *bench) cloudFake {
			t.Helper()
			return newGCPFake(t, b)
		}},
		{TargetAzure, azureRepo(), azureRefresh, func(t *testing.T, b *bench) cloudFake {
			t.Helper()
			return newAzureFake(t, b)
		}},
	}
}

// @obligation SV-98
// @obligation AC-60
// TestAC60EachCloudPushesTheAgentImageWithItsRegistryLoginHeldInMemoryThroughTheRealDriver runs --push through each
// shipped cloud target against its API fake: the push carries the driver's own registry login, nothing prints it and
// no Docker config file is written.
func TestAC60EachCloudPushesTheAgentImageWithItsRegistryLoginHeldInMemoryThroughTheRealDriver(t *testing.T) {
	for _, cloud := range wiredClouds() {
		t.Run(cloud.target, func(t *testing.T) {
			b := newBench(t)
			cloud.fake(t, b)
			home := t.TempDir()
			t.Setenv("HOME", home)
			api := serveDocker(t, b, agentLayers())
			result, code, out := b.run(t, cloudArgs(cloud.target, "--push", localAgent))
			if code != 0 || result.Pushed != cloud.repo+"@"+drivertest.Digest(pushedDigestN) ||
				!slices.Contains(api.seen(), "push "+cloud.repo) {
				t.Fatalf("AC-60 got %d %+v, calls %v", code, result, api.seen())
			}
			login, err := agentimage.LoginOf(api.auth)
			if err != nil || login.Password != cloud.password || !strings.HasPrefix(cloud.repo, login.ServerAddress+"/") {
				t.Fatalf("AC-60 the push carried %v, %v", login, err)
			}
			if strings.Contains(out, cloud.password) {
				t.Fatal("AC-60 the registry login was printed")
			}
			if _, err := os.Stat(filepath.Join(home, ".docker")); !os.IsNotExist(err) {
				t.Fatalf("AC-60 a Docker config folder was written: %v", err)
			}
		})
	}
}

// @obligation SV-98
// @obligation AC-60
// TestAC60EachCloudDeploysTheSignedAgentImageByDigestThroughTheRealDriver runs --image through each shipped cloud
// target: the one environment runs the agent image by digest, and no connector environment is made beside it.
func TestAC60EachCloudDeploysTheSignedAgentImageByDigestThroughTheRealDriver(t *testing.T) {
	for _, cloud := range wiredClouds() {
		t.Run(cloud.target, func(t *testing.T) {
			b := newBench(t)
			fake := cloud.fake(t, b)
			customer := drivertest.NewSigner(t)
			args := signedAgentIn(t, b, signedAt{cloud.repo, customer, customer, drivertest.Digest(1)},
				cloudArgs(cloud.target))
			result, code, _ := b.run(t, args)
			running, held := fake.running()
			if code != 0 || result.Digest != drivertest.Digest(pushedDigestN) ||
				running != cloud.repo+"@"+result.Digest && running != result.Digest || held != 1 || result.Connector != "" {
				t.Fatalf("AC-60 got %d %+v, running %s in %d environments", code, result, running, held)
			}
		})
	}
}

// @obligation SV-98
// @obligation AC-61
// TestAC61EachCloudStopsBeforeAnyCloudChangeWhenACredentialOrTheRegionIsMissing runs each shipped cloud target with
// one credential key unset, then with no region, and proves the cloud's API took no write and the refusal names it.
func TestAC61EachCloudStopsBeforeAnyCloudChangeWhenACredentialOrTheRegionIsMissing(t *testing.T) {
	for _, cloud := range wiredClouds() {
		t.Run(cloud.target, func(t *testing.T) {
			b := newBench(t)
			fake := cloud.fake(t, b)
			gone := prefix + cloudKeys()[cloud.target][0]
			kept := b.env[gone]
			delete(b.env, gone)
			if result, code, _ := b.run(t, cloudArgs(cloud.target)); code != exitRefused ||
				!strings.Contains(result.Recover, gone) {
				t.Fatalf("AC-61 got %d %+v", code, result)
			}
			b.env[gone] = kept
			noRegion := []string{targetFlag, cloud.target, flagAccount, "acme-project-1", flagCredentials, envPrefix}
			if result, _, _ := b.run(t, noRegion); !strings.Contains(result.Recover, flagRegion) || fake.changes() != 0 {
				t.Fatalf("AC-61 got %+v after %d writes", result, fake.changes())
			}
		})
	}
}

// @obligation SV-98
// @obligation AC-62
// TestAC62EachCloudRollsBackToAKeptReleaseThroughTheRealDriverWithNoBuildPushOrSign deploys the agent image, rolls
// back to a kept release the cloud no longer holds (deployed by digest), reruns it with no new release, and points
// back at the first release the cloud still holds.
func TestAC62EachCloudRollsBackToAKeptReleaseThroughTheRealDriverWithNoBuildPushOrSign(t *testing.T) {
	for _, cloud := range wiredClouds() {
		t.Run(cloud.target, func(t *testing.T) { wiredRollback(t, cloud) })
	}
}

func wiredRollback(t *testing.T, cloud wiredCloud) {
	t.Helper()
	b := newBench(t)
	fake := cloud.fake(t, b)
	customer := drivertest.NewSigner(t)
	if _, code, _ := b.run(t, signedAgentIn(t, b, signedAt{cloud.repo, customer, customer, drivertest.Digest(1)},
		cloudArgs(cloud.target))); code != 0 {
		t.Fatal("AC-62 the first deploy failed")
	}
	b.recordFor(t, recordAt{cloud.target, cloud.repo}, 6, keptOne{n: pushedDigestN, runtime: 1, signer: customer},
		keptOne{n: 6, runtime: 3, signer: customer})
	rollback := cloudArgs(cloud.target, "--rollback-kept", "--root", b.dir, "--image-key",
		filepath.Join(b.dir, "customer.pub"))
	made := 0
	for i := range 2 {
		if result, code, _ := b.run(t, rollback); code != 0 || result.Digest != drivertest.Digest(6) {
			t.Fatalf("AC-62 got %d %+v", code, result)
		}
		running, _ := fake.running()
		if !strings.HasSuffix(running, drivertest.Digest(6)) || i == 1 && fake.releases() != made {
			t.Fatalf("AC-62 run %d left %s running after %d releases, then %d", i, running, made, fake.releases())
		}
		made = fake.releases()
	}
	result, code, _ := b.run(t, append(rollback, "--rollback-digest", drivertest.Digest(pushedDigestN)))
	if running, _ := fake.running(); code != 0 || !strings.HasSuffix(running, drivertest.Digest(pushedDigestN)) {
		t.Fatalf("AC-62 pointing back gave %d %+v, running %s", code, result, running)
	}
}
