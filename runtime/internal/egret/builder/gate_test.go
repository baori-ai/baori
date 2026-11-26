package builder

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// builders lists the started builder containers, leaving the proxies out.
func builders(docker *standin) []string {
	return slices.DeleteFunc(docker.started(), func(name string) bool {
		return strings.HasSuffix(name, "-proxy") || strings.HasSuffix(name, "-probe")
	})
}

// held makes every builder container wait for its own channel, so a test decides when each build ends.
func held(docker *standin) map[string]chan struct{} {
	holds := map[string]chan struct{}{}
	var mu sync.Mutex
	docker.behave = func(name string, _ []string) outcome {
		does := okOutcome()
		if strings.HasSuffix(name, "-proxy") || strings.HasSuffix(name, "-probe") {
			return does
		}
		mu.Lock()
		defer mu.Unlock()
		holds[name] = make(chan struct{})
		does.hold = holds[name]
		return does
	}
	return holds
}

func codeIs(err error, code string) bool {
	var refusal egret.Refusal
	return errors.As(err, &refusal) && refusal.Code == code
}

// @obligation AC-29
// TestFailClosedAndTwoSlots proves a stand-in engine without runsc refuses with builder-sandbox-missing and starts
// nothing, and with runsc, of three builds the third starts only after one of the first two ends.
func TestFailClosedAndTwoSlots(t *testing.T) {
	bare := newStandin()
	_, err := fixture(t, bare, "a").Build(t.Context(), release("a"), digestOf("a"))
	if !codeIs(err, CodeSandboxMissing) || !strings.Contains(err.Error(), "baori release --image") {
		t.Fatalf("got %v", err)
	}
	if bare.has("POST /containers") || bare.has("POST /volumes") || bare.has("POST /networks") {
		t.Fatal("a refused build reached the engine past /info")
	}
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		holds := held(docker)
		b := fixture(t, docker, "a", "b", "c")
		var wg sync.WaitGroup
		for _, word := range []string{"a", "b", "c"} {
			wg.Go(func() { _, _ = b.Build(t.Context(), release(word), digestOf(word)) })
			synctest.Wait()
		}
		running := builders(docker)
		if len(running) != 2 {
			t.Fatalf("started %v, want two", running)
		}
		close(holds[running[0]])
		synctest.Wait()
		if got := builders(docker); len(got) != 3 {
			t.Fatalf("after one ended, started %v", got)
		}
		for _, name := range builders(docker)[1:] {
			close(holds[name])
		}
		wg.Wait()
	})
}

// @obligation AC-55
// TestTimeoutFreesSlot proves a hanging build is killed when the 15 minute limit passes, not one second before, fails
// with builder-timeout, and frees its slot for the next build.
func TestTimeoutFreesSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		docker.behave = func(name string, _ []string) outcome {
			return outcome{hang: !strings.HasSuffix(name, "-proxy")}
		}
		b := fixture(t, docker, "a", "b", "c")
		b.cfg.Slots = 1
		b.gate = newGate(1, 8)
		errs := make(chan error, 1)
		start := time.Now()
		go func() {
			_, err := b.Build(t.Context(), release("a"), digestOf("a"))
			errs <- err
		}()
		time.Sleep(15*time.Minute - time.Second)
		synctest.Wait()
		if docker.has("POST /containers/baori-build-" + strings.TrimPrefix(digestOf("a"), "sha256:")[:16] + "/kill") {
			t.Fatal("killed one second before the limit")
		}
		err := <-errs
		if !codeIs(err, CodeTimeout) || time.Since(start) != 15*time.Minute {
			t.Fatalf("got %v after %v", err, time.Since(start))
		}
		docker.behave = func(string, []string) outcome { return okOutcome() }
		if _, err := b.Build(t.Context(), release("b"), digestOf("b")); err != nil {
			t.Fatalf("the next build did not get the slot: %v", err)
		}
	})
}

// @obligation AC-58
// TestQueueAndJoin proves with two builds running and eight waiting a ninth waiting build is refused with
// builder-busy, and a duplicate request for a running source digest joins that build and gets its result.
func TestQueueAndJoin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		hold := make(chan struct{})
		docker.behave = func(string, []string) outcome {
			does := okOutcome()
			does.hold = hold
			return does
		}
		words := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}
		b := fixture(t, docker, words...)
		var wg sync.WaitGroup
		for _, word := range words[:10] {
			wg.Go(func() { _, _ = b.Build(t.Context(), release(word), digestOf(word)) })
		}
		synctest.Wait()
		if _, err := b.Build(t.Context(), release("k"), digestOf("k")); !codeIs(err, CodeBusy) {
			t.Fatalf("the ninth waiting build got %v", err)
		}
		running := strings.TrimPrefix(builders(docker)[0], "baori-build-")
		joined := make(chan chain.BuildResult, 1)
		for _, word := range words {
			if strings.HasPrefix(strings.TrimPrefix(release(word).Digest, "sha256:"), running) {
				go func() {
					result, _ := b.Build(t.Context(), release(word), digestOf(word))
					joined <- result
				}()
			}
		}
		synctest.Wait()
		close(hold)
		wg.Wait()
		if got := <-joined; got.Image == "" || len(builders(docker)) != 10 {
			t.Fatalf("the duplicate got %+v; builds started %d", got, len(builders(docker)))
		}
	})
}
