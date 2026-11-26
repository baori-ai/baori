package builder

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// verifyLine is what builder.mjs prints last in verify mode.
const verifyLine = `{"case_tests":{"passed":3,"failed":1},"attacks":{"held":4,"failed":0}}`

// TestVerifyRerunsTheMadeUpCopiesWithNoNetwork proves verify runs the build's scratch in the sandbox with no network
// and no proxy, records the counts for observed state, removes the scratch, and a second verify of the same image
// is refused.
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
	docker.behave = func(string, []string) outcome { return outcome{logs: "npm notice\n" + verifyLine + "\n"} }
	live, err := b.Verify(t.Context(), result.Image)
	want := egret.LiveResult{
		ReleaseDigest: release("a").Digest, CaseTests: egret.CaseTestCounts{Passed: 3, Failed: 1},
		Attacks: egret.AttackCounts{Held: 4}, At: live.At,
	}
	if err != nil || live != want || *b.Live(t.Context()) != want {
		t.Fatalf("got %+v %v", live, err)
	}
	name := buildName("a")
	host, _ := docker.creates(name + "-verify")["HostConfig"].(map[string]any)
	fieldsAre(t, host, map[string]any{"NetworkMode": "none", "Runtime": RuntimeGVisor})
	if strings.Contains(strings.Join(docker.boxEnv(name+"-verify"), " "), "proxy") {
		t.Fatal("the verify sandbox was given the proxy")
	}
	nothingLeft(t, docker, "a")
	if _, err := b.Verify(t.Context(), result.Image); !codeIs(err, CodeFailed) {
		t.Fatalf("a second verify got %v", err)
	}
}

// TestVerifyFailsWithoutCountsOrSandbox proves a verify run that prints no counts, a missing sandbox runtime, a hung
// verify run and a failing engine each fail the verify.
func TestVerifyFailsWithoutCountsOrSandbox(t *testing.T) {
	cases := []struct {
		name  string
		setup func(docker *standin)
		code  string
	}{
		{"no counts", func(d *standin) { d.behave = func(string, []string) outcome { return outcome{logs: "{}"} } }, ""},
		{"no runtime", func(d *standin) { d.runtimes = nil }, CodeSandboxMissing},
		{"no start", func(d *standin) { d.fails = "POST /containers/" + "baori-build-" }, ""},
		{"no create", func(d *standin) { d.fails = createCall }, ""},
		{"no logs", func(d *standin) { d.fails = "GET /containers/" }, ""},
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

// TestVerifyStopsAtTheTimeLimitAndWithItsContext proves a hung verify run fails with builder-timeout and a verify
// waiting for a slot stops when its context ends.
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
		b.built["sha256:x"] = built{volume: "v", release: "r"}
		b.gate.slots <- struct{}{}
		b.gate.slots <- struct{}{}
		go func() {
			time.Sleep(time.Second)
			cancel()
		}()
		if _, err := b.Verify(ctx, "sha256:x"); err == nil {
			t.Fatal("a verify with no free slot and a cancelled context gave no error")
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
