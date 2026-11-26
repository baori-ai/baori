package builder

import (
	"context"
	"encoding/base64"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// TestTestCopyNeverRemovesAnImageProductionShares proves a test copy that moves on from a build whose image a
// production release shares takes only its own release's name off it, so production's image stays, and nothing is
// ever removed with force.
//
// @obligation AC-27
func TestTestCopyNeverRemovesAnImageProductionShares(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a", "b")
	production, err := b.Build(t.Context(), release("production"), digestOf("a"))
	if err != nil {
		t.Fatal(err)
	}
	copied, err := b.Build(t.Context(), release("copy one"), digestOf("a"))
	if err != nil || copied.Image != production.Image {
		t.Fatalf("the copy of the same source got %+v %v", copied, err)
	}
	if err := b.KeepLatestTestCopy(t.Context(), "preview", copied.Image); err != nil {
		t.Fatal(err)
	}
	docker.behave = func(string, []string) outcome {
		does := okOutcome()
		does.output[toolsFile] = `{"tools":2}`
		return does
	}
	next, err := b.Build(t.Context(), release("copy two"), digestOf("b"))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.KeepLatestTestCopy(t.Context(), "preview", next.Image); err != nil {
		t.Fatal(err)
	}
	productionKept(t, b, docker, production.Image)
}

// productionKept fails the test unless production's image and record stay, the test copy's earlier release went by
// its own name, and nothing was forced.
func productionKept(t *testing.T, b *Builder, docker *standin, image string) {
	t.Helper()
	untagged := docker.has("DELETE /images/" + imageName(release("copy one").Digest))
	if _, ok := b.images[release("production").Digest]; !ok || !docker.held(image) || docker.forced || !untagged {
		t.Fatalf("production's image held %t, forced %t: %v", docker.held(image), docker.forced, docker.calls)
	}
}

// TestTestCopyLeavesAnImageAContainerRuns proves a test copy whose earlier image a container still runs keeps the
// build for the retention sweep and does not fail the new build.
//
// @obligation AC-27
func TestTestCopyLeavesAnImageAContainerRuns(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a", "b")
	first, _ := b.Build(t.Context(), release("copy one"), digestOf("a"))
	_ = b.KeepLatestTestCopy(t.Context(), "preview", first.Image)
	docker.inUse[first.Image] = true
	docker.behave = func(string, []string) outcome {
		does := okOutcome()
		does.output[toolsFile] = `{"tools":2}`
		return does
	}
	second, _ := b.Build(t.Context(), release("copy two"), digestOf("b"))
	if err := b.KeepLatestTestCopy(t.Context(), "preview", second.Image); err != nil || !docker.held(first.Image) {
		t.Fatalf("got %v, the running image held %t", err, docker.held(first.Image))
	}
}

// TestScratchWatchFailsClosed proves a build whose scratch cannot be measured is killed and fails with
// builder-failed, and a scratch past the cap is caught within a second or two.
//
// @obligation AC-57
func TestScratchWatchFailsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		docker.dfFails = true
		docker.behave = func(string, []string) outcome { return outcome{hang: true} }
		if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); !codeIs(err, CodeFailed) {
			t.Fatalf("an unmeasurable scratch got %v", err)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		name := buildName("a")
		docker.behave = func(box string, _ []string) outcome {
			if box == name {
				docker.volumes[name] = 4<<30 + 1
			}
			return outcome{hang: true}
		}
		start := time.Now()
		if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); !codeIs(err,
			CodeScratchFull) || time.Since(start) > 2*time.Second {
			t.Fatalf("a full scratch got %v after %v", err, time.Since(start))
		}
	})
}

// TestEngineDiskBelowTheFloorFailsTheBuild proves the builder is told the free space floor and a build that finds
// the engine's disk, where its scratch lives, below it fails with builder-disk-low.
//
// @obligation AC-57
func TestEngineDiskBelowTheFloorFailsTheBuild(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	docker.behave = func(string, []string) outcome { return outcome{exit: exitDiskLow} }
	if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); !codeIs(err, CodeDiskLow) {
		t.Fatalf("got %v", err)
	}
	if !slices.Contains(docker.boxEnv(buildName("a")), "BUILDER_MIN_FREE=4294967296") {
		t.Fatalf("the builder was not told the floor: %v", docker.boxEnv(buildName("a")))
	}
}

// TestRuntimeThatLandsOnTheHostKernelIsRefused proves a runtime named runsc that runs the probe on the engine's own
// kernel, as a runtime entry pointing at runc does, refuses the build with builder-sandbox-missing before the build
// container is made.
//
// @obligation AC-29
func TestRuntimeThatLandsOnTheHostKernelIsRefused(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	docker.landed = docker.kernel
	if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); !codeIs(err,
		CodeSandboxMissing) {
		t.Fatalf("got %v", err)
	}
	if slices.Contains(docker.started(), buildName("a")) || docker.has("POST /volumes") {
		t.Fatal("a build ran on the host's kernel")
	}
	host, _ := docker.creates(buildName("a") + "-probe")["HostConfig"].(map[string]any)
	fieldsAre(t, host, map[string]any{fieldRuntime: RuntimeGVisor, fieldNetwork: "none"})
}

// TestWholeBuildIsTimed proves an engine call that hangs before the build container starts, here the source upload,
// fails the build with builder-timeout at the time limit and frees its slot.
//
// @obligation AC-55
func TestWholeBuildIsTimed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		docker.stall = "PUT /containers/"
		b := fixture(t, docker, "a")
		if _, err := b.Build(t.Context(), release("a"), digestOf("a")); !codeIs(err, CodeTimeout) {
			t.Fatalf("a hung upload got %v", err)
		}
		synctest.Wait()
		if len(b.gate.slots) != 0 {
			t.Fatal("the slot stayed taken")
		}
	})
}

// TestCanaryInDisguiseIsCaught proves a canary printed reversed, in base64 at any alignment or after a megabyte of
// padding is caught.
//
// @obligation AC-28
func TestCanaryInDisguiseIsCaught(t *testing.T) {
	disguise := map[string]func(string) string{
		"reversed": func(value string) string {
			out := []byte(value)
			slices.Reverse(out)
			return string(out)
		},
		"base64": func(value string) string { return base64.StdEncoding.EncodeToString([]byte("x" + value)) },
		"base64 url": func(value string) string {
			return base64.RawURLEncoding.EncodeToString([]byte("xy" + value))
		},
		"after padding": func(value string) string { return strings.Repeat("p", 2<<20) + value },
	}
	for name, hide := range disguise {
		docker := newStandin(RuntimeGVisor)
		docker.behave = func(box string, env []string) outcome {
			if box != buildName("a") {
				return okOutcome()
			}
			_, value, _ := strings.Cut(env[0], "=")
			does := okOutcome()
			does.logs = hide(value)
			return does
		}
		if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); !codeIs(err,
			CodeEnvRead) {
			t.Fatalf("%s: got %v", name, err)
		}
	}
}

// TestJoinedCallerOutlivesTheFirstCaller proves a build whose first caller stops waiting still runs to its end and
// hands its result to a caller that joined it.
//
// @obligation AC-58
func TestJoinedCallerOutlivesTheFirstCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		hold := holding(docker)
		b := fixture(t, docker, "a")
		first, cancel := context.WithCancel(t.Context())
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := b.Build(first, release("one"), digestOf("a")); err == nil {
				t.Error("the cancelled first caller got a result")
			}
		})
		synctest.Wait()
		var joined error
		wg.Go(func() { _, joined = b.Build(t.Context(), release("two"), digestOf("a")) })
		synctest.Wait()
		cancel()
		synctest.Wait()
		close(hold)
		wg.Wait()
		if joined != nil {
			t.Fatalf("the joined caller got %v", joined)
		}
	})
}

// TestProxyRunsInTheSandboxRuntime proves the egress proxy is created under the same VM-class runtime as the build.
//
// @obligation AC-28
func TestProxyRunsInTheSandboxRuntime(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); err != nil {
		t.Fatal(err)
	}
	host, _ := docker.creates(buildName("a") + "-proxy")["HostConfig"].(map[string]any)
	fieldsAre(t, host, map[string]any{fieldRuntime: RuntimeGVisor})
}

// TestScratchIsPerRelease proves two releases of one source each build in a scratch named for the release, and
// neither scratch outlives its build.
//
// @obligation AC-57
func TestScratchIsPerRelease(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	buildTwice(t, b)
	for _, word := range []string{"one", "two"} {
		if !docker.has("POST /containers/" + buildName(word) + "/start") {
			t.Fatalf("release %s did not build in its own scratch: %v", word, docker.started())
		}
	}
	if len(docker.volumes) != 0 {
		t.Fatalf("a scratch outlived its build: %v", docker.volumes)
	}
}
