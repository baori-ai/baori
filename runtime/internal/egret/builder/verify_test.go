package builder

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// verifyLine is the result file builder.mjs writes in verify mode.
const verifyLine = `{"case_tests":{"passed":3,"failed":1},"attacks":{"held":4,"failed":0}}`

// verifyName is the name of the verify sandbox and its fresh scratch for an image.
func verifyName(image string) string {
	return "baori-verify-" + strings.TrimPrefix(image, "sha256:")[:16]
}

// verifying makes every container write the result file with the counts and exit 0.
func verifying(docker *standin) {
	docker.behave = func(string, []string) outcome { return outcome{output: map[string]string{resultName: verifyLine}} }
}

// TestVerifyRerunsTheMadeUpCopiesWithNoNetwork proves verify runs the pinned runner over a fresh scratch holding the
// source archive alone, in the sandbox with no network and no proxy, records the counts from the result file for
// observed state and removes its scratch and container; a verify of an image no build made is refused.
//
// @obligation AC-33
func TestVerifyRerunsTheMadeUpCopiesWithNoNetwork(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	if b.Live(t.Context()) != nil {
		t.Fatal("a result before any verify")
	}
	result, err := b.Build(t.Context(), release("a"), digestOf("a"))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	verifying(docker)
	live, err := b.Verify(t.Context(), result.Image)
	want := egret.LiveResult{
		ReleaseDigest: release("a").Digest, CaseTests: egret.CaseTestCounts{Passed: 3, Failed: 1},
		Attacks: egret.AttackCounts{Held: 4}, At: live.At,
	}
	if err != nil || live != want || *b.Live(t.Context()) != want {
		t.Fatalf("got %+v %v", live, err)
	}
	name := verifyName(result.Image)
	host, _ := docker.creates(name)["HostConfig"].(map[string]any)
	fieldsAre(t, host, map[string]any{fieldNetwork: "none", fieldRuntime: RuntimeGVisor})
	if strings.Contains(strings.Join(docker.boxEnv(name), " "), "proxy") {
		t.Fatal("the verify sandbox was given the proxy")
	}
	freshScratch(t, docker, host, name)
	if _, err := b.Verify(t.Context(), digestOf("never built")); !codeIs(err, CodeFailed) {
		t.Fatalf("a verify of an image no build made got %v", err)
	}
}

// freshScratch fails the test unless the verify ran over its own scratch holding the source archive, and left
// nothing.
func freshScratch(t *testing.T, docker *standin, host map[string]any, name string) {
	t.Helper()
	mounts, _ := host["Mounts"].([]any)
	if len(mounts) != 1 || mounts[0].(map[string]any)["Source"] != name ||
		!strings.Contains(strings.Join(docker.put[name], " "), "source.tar.zst") {
		t.Fatalf("the verify ran over %v holding %v, want its own fresh scratch with the source", mounts, docker.put[name])
	}
	nothingLeft(t, docker, "a")
	if _, ok := docker.volumes[name]; ok {
		t.Fatal("the verify scratch stayed")
	}
}

// TestVerifyNeverTrustsWhatTheBuildWrote proves the verify reads its counts from the result file the pinned runner
// writes and nothing else: counts printed in the logs, a result file with a field more, a non-zero exit with a good
// result file and a canary in the output each fail it, and the verify never mounts the build's scratch.
//
// @obligation AC-33
func TestVerifyNeverTrustsWhatTheBuildWrote(t *testing.T) {
	cases := map[string]func(name string, env []string) outcome{
		"counts in the logs": func(string, []string) outcome { return outcome{logs: verifyLine + "\n"} },
		"a field more": func(string, []string) outcome {
			return outcome{output: map[string]string{resultName: `{"case_tests":{"passed":1,"failed":0},` +
				`"attacks":{"held":1,"failed":0},"trusted":true}`}}
		},
		"a non-zero exit": func(string, []string) outcome {
			return outcome{exit: 1, output: map[string]string{resultName: verifyLine}}
		},
		"a canary": func(_ string, env []string) outcome {
			return outcome{logs: env[0], output: map[string]string{resultName: verifyLine}}
		},
	}
	for name, behave := range cases {
		docker := newStandin(RuntimeGVisor)
		b := fixture(t, docker, "a")
		result, err := b.Build(t.Context(), release("a"), digestOf("a"))
		if err != nil {
			t.Fatalf("%s: build: %v", name, err)
		}
		docker.behave = behave
		if _, err := b.Verify(t.Context(), result.Image); err == nil {
			t.Fatalf("%s: the verify took the result", name)
		}
		host, _ := docker.creates(verifyName(result.Image))["HostConfig"].(map[string]any)
		mounts, _ := host["Mounts"].([]any)
		if len(mounts) > 0 && mounts[0].(map[string]any)["Source"] == buildName("a") {
			t.Fatalf("%s: the verify mounted the build's scratch", name)
		}
	}
}

// TestVerifyFailsWithoutCountsOrSandbox proves a verify run that writes no counts, a missing sandbox runtime, a probe
// that lands on the engine's own kernel and a failing engine each fail the verify.
func TestVerifyFailsWithoutCountsOrSandbox(t *testing.T) {
	cases := []struct {
		name  string
		setup func(docker *standin)
		code  string
	}{
		{"no counts", func(d *standin) { d.behave = func(string, []string) outcome { return outcome{logs: "{}"} } }, ""},
		{"no runtime", func(d *standin) { d.runtimes = nil }, CodeSandboxMissing},
		{"on runc", func(d *standin) { d.landed = d.kernel }, CodeSandboxMissing},
		{"no start", func(d *standin) { d.fails = "POST /containers/" + "baori-verify-" }, ""},
		{"no create", func(d *standin) { d.fails = createCall }, ""},
		{"no logs", func(d *standin) { d.fails = "GET /containers/" }, ""},
		{"no scratch", func(d *standin) { d.fails = "POST /volumes" }, ""},
	}
	for _, one := range cases {
		docker := newStandin(RuntimeGVisor)
		b := fixture(t, docker, "a")
		result, err := b.Build(t.Context(), release("a"), digestOf("a"))
		if err != nil {
			t.Fatalf("%s: build: %v", one.name, err)
		}
		one.setup(docker)
		_, err = b.Verify(t.Context(), result.Image)
		if err == nil || (one.code != "" && !codeIs(err, one.code)) {
			t.Fatalf("%s got %v", one.name, err)
		}
	}
}

// TestVerifyStopsAtTheTimeLimitAndWithItsContext proves a hung verify run fails with builder-timeout, a verify waiting
// for a slot stops when its context ends, and a verify that finds the queue full is refused with builder-busy.
//
// @obligation AC-58
func TestVerifyStopsAtTheTimeLimitAndWithItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		b := fixture(t, docker, "a")
		result, _ := b.Build(t.Context(), release("a"), digestOf("a"))
		docker.behave = func(string, []string) outcome { return outcome{hang: true} }
		_, err := b.Verify(t.Context(), result.Image)
		if !codeIs(err, CodeTimeout) {
			t.Fatalf("a hung verify got %v", err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		b.gate.slots <- struct{}{}
		b.gate.slots <- struct{}{}
		b.gate.in = b.cfg.Slots
		go func() {
			time.Sleep(time.Second)
			cancel()
		}()
		if _, err := b.Verify(ctx, result.Image); err == nil {
			t.Fatal("a verify with no free slot and a cancelled context gave no error")
		}
		b.gate.in = b.cfg.Slots + b.cfg.Queue
		if _, err := b.Verify(t.Context(), result.Image); !codeIs(err, CodeBusy) {
			t.Fatalf("a verify past a full queue got %v, want builder-busy", err)
		}
	})
}

// TestLayoutsReadTheB26Files proves the layout reader reads plans, entries and tools from /var/task of an image and
// removes the container it read them through.
func TestLayoutsReadTheB26Files(t *testing.T) {
	docker := newStandin()
	docker.behave = func(string, []string) outcome { return outcome{} }
	layouts := Layouts{Docker: docker.client()}
	docker.boxes["seed"] = &box{does: outcome{}}
	docker.layout = map[string]string{
		"task/entries.json": "{}", "task/plans/refund.json": "{}", "task/guard": "binary", "task/tools.json": "[]",
	}
	layout, err := layouts.Read(t.Context(), "sha256:ab")
	if err != nil || len(layout.Files) != 3 || string(layout.Files["plans/refund.json"]) != "{}" {
		t.Fatalf("got %v %v", layout.Files, err)
	}
	if len(docker.boxes) != 1 {
		t.Fatal("the layout container was left behind")
	}
	for _, fails := range []string{createCall, "GET /containers/"} {
		docker.fails = fails
		if _, err := layouts.Read(t.Context(), "sha256:ab"); err == nil {
			t.Fatalf("a failing %s gave no error", fails)
		}
	}
	docker.fails = ""
	docker.layout = map[string]string{"broken": ""}
	docker.rawArchive = []byte("not a tar")
	if _, err := layouts.Read(t.Context(), "sha256:ab"); err == nil {
		t.Fatal("a broken archive gave no error")
	}
}
