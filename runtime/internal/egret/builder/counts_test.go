package builder

import (
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/builder/egressproxy"
)

// @obligation AC-61
// TestBuilderCounts proves a builder that ran one build, failed one and refused one for a missing sandbox reports
// builds_run, builds_failed, refused_sandbox_missing and queue_wait_seconds as integers with the last build's state,
// and the proxy log names each refused host.
func TestBuilderCounts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		b := fixture(t, docker, "a", "b", "c")
		b.gate = newGate(1, 8)
		hold := holding(docker)
		first := make(chan struct{})
		go func() {
			defer close(first)
			_, _ = b.Build(t.Context(), release("a"), digestOf("a"))
		}()
		synctest.Wait()
		failing := make(chan error, 1)
		go func() {
			_, err := b.Build(t.Context(), release("b"), digestOf("b"))
			failing <- err
		}()
		synctest.Wait()
		if state, _ := b.Observe(t.Context()); state.State != egret.BuildQueued {
			t.Fatalf("a waiting build is %+v", state)
		}
		time.Sleep(90 * time.Second)
		docker.behave = func(string, []string) outcome { return outcome{exit: 2} }
		close(hold)
		if err := <-failing; err == nil {
			t.Fatal("the failing build did not fail")
		}
		<-first
		docker.runtimes = nil
		_, _ = b.Build(t.Context(), release("c"), digestOf("c"))
		state, counts := b.Observe(t.Context())
		want := egret.BuilderCounts{BuildsRun: 2, BuildsFailed: 1, RefusedSandboxMissing: 1, QueueWaitSeconds: 90}
		if *counts != want || state.Code != CodeSandboxMissing || state.State != egret.BuildFailed {
			t.Fatalf("got %+v %+v", state, counts)
		}
		integersOnly(t, counts)
	})
}

// TestBuilderRefusedHostsAreRead reads each host the egress proxy refused from its log lines.
func TestBuilderRefusedHostsAreRead(t *testing.T) {
	refused := `{"event":"builder-host-refused","host":"example.com:443"}` + "\n" +
		`{"event":"builder-host-refused","host":"github.com:443"}` + "\n"
	if got := egressproxy.RefusedHosts([]byte(refused)); len(got) != 2 || got[1] != "github.com:443" {
		t.Fatalf("refused hosts %v", got)
	}
}

// integersOnly fails the test unless every counter encodes as a whole number.
func integersOnly(t *testing.T, counts *egret.BuilderCounts) {
	t.Helper()
	encoded, _ := json.Marshal(counts)
	var read map[string]any
	_ = json.Unmarshal(encoded, &read)
	for key, value := range read {
		if number, ok := value.(float64); !ok || number != float64(int(number)) {
			t.Fatalf("%s is not an integer: %s", key, encoded)
		}
	}
}

// TestBuiltStateAndTestCopies proves a built build is reported built, and a test copy keeps only its latest image.
func TestBuiltStateAndTestCopies(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a", "b")
	if state, counts := b.Observe(t.Context()); state != nil || *counts != (egret.BuilderCounts{}) {
		t.Fatalf("before any build: %+v %+v", state, counts)
	}
	first, _ := b.Build(t.Context(), release("a"), digestOf("a"))
	docker.behave = func(string, []string) outcome {
		does := okOutcome()
		does.output[".baori/plans/refund.json"] = `{"plan":2}`
		return does
	}
	second, _ := b.Build(t.Context(), release("b"), digestOf("b"))
	if state, _ := b.Observe(t.Context()); state.State != egret.BuildBuilt || state.ReleaseDigest != release("b").Digest {
		t.Fatalf("got %+v", state)
	}
	for _, image := range []string{first.Image, first.Image, second.Image} {
		if err := b.KeepLatestTestCopy(t.Context(), "test-1", image); err != nil {
			t.Fatalf("keeping %s: %v", image, err)
		}
	}
	onlyLatestKept(t, docker, first.Image, second.Image)
}

// onlyLatestKept fails the test unless the engine holds the latest image alone, the earlier one went by its release's
// name, and nothing was forced.
func onlyLatestKept(t *testing.T, docker *standin, earlier, latest string) {
	t.Helper()
	removed := docker.calls[len(docker.calls)-1] == "DELETE /images/"+imageName(release("a").Digest)+":"+builtTag
	if docker.held(earlier) || !docker.held(latest) || docker.forced || !removed {
		t.Fatalf("the test copy kept the earlier build %t and the latest %t, forced %t", docker.held(earlier),
			docker.held(latest), docker.forced)
	}
}
