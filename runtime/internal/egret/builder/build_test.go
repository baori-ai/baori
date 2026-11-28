package builder

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/egret/builder/egressproxy"
)

// contextFiles reads an image build context the stand-in received.
func contextFiles(t *testing.T, data []byte) map[string]string {
	t.Helper()
	files := map[string]string{}
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		header, err := tr.Next()
		if err != nil {
			return files
		}
		body, _ := io.ReadAll(tr)
		files[header.Name] = string(body)
	}
}

// @obligation AC-27
// TestSameLayoutAsB26 proves a signed source builds into an image whose Dockerfile equals
// packages/contract/conformance/image-layout/Dockerfile, with the plans, entries and tools alone in its context.
func TestSameLayoutAsB26(t *testing.T) {
	kit, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "contract", "conformance",
		"image-layout", "Dockerfile"))
	if err != nil {
		t.Fatalf("reading the image-layout kit: %v", err)
	}
	docker := newStandin(RuntimeGVisor)
	result, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a"))
	if err != nil || result.ReleaseDigest != release("a").Digest {
		t.Fatalf("build: %+v %v", result, err)
	}
	files := contextFiles(t, docker.images[result.Image])
	names := []string{}
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	want := []string{".baori/entries.json", ".baori/plans/refund.json", toolsFile, "Dockerfile"}
	if files["Dockerfile"] != string(kit) || Dockerfile(Defaults()) != string(kit) || !slices.Equal(names, want) {
		t.Fatalf("the context holds %v with Dockerfile:\n%s", names, files["Dockerfile"])
	}
	name := buildName("a")
	if got := docker.put[name]; !slices.Equal(got, []string{
		".canary/", ".canary/secret", "source.tar.zst", ".ca/", egressproxy.TrustFile,
	}) {
		t.Fatalf("the scratch got %v", got)
	}
}

// @obligation AC-27
// TestFailedBuildKeepsPrevious proves a failing build removes its own scratch and leaves the image of the previous
// build, the running release, untouched: no container of the release is stopped and no image of it is removed.
func TestFailedBuildKeepsPrevious(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a", "b")
	previous, err := b.Build(t.Context(), release("a"), digestOf("a"))
	if err != nil {
		t.Fatalf("the first build: %v", err)
	}
	docker.behave = func(string, []string) outcome { return outcome{exit: 1} }
	if _, err := b.Build(t.Context(), release("b"), digestOf("b")); !codeIs(err, CodeFailed) {
		t.Fatalf("the failing build got %v", err)
	}
	if _, ok := docker.images[previous.Image]; !ok || docker.has("DELETE /images") {
		t.Fatal("the failed build removed the previous image")
	}
	nothingLeft(t, docker, "b")
	onlyBuildContainers(t, docker)
}

// nothingLeft fails the test if the build of word left its scratch, a container or a network.
func nothingLeft(t *testing.T, docker *standin, word string) {
	t.Helper()
	if _, ok := docker.volumes[buildName(word)]; ok || len(docker.boxes) != 0 || len(docker.networks) != 0 {
		t.Fatalf("left behind: volumes %v, containers %d, networks %v", docker.volumes, len(docker.boxes),
			docker.networks)
	}
}

// onlyBuildContainers fails the test if any call touched a container other than a build's own.
func onlyBuildContainers(t *testing.T, docker *standin) {
	t.Helper()
	for _, call := range docker.calls {
		_, rest, ok := strings.Cut(call, " /containers/")
		if ok && rest != create && !strings.HasPrefix(rest, "baori-build-") {
			t.Fatalf("a container outside the builds was touched: %s", call)
		}
	}
}

// @obligation AC-28
// TestCanariesFailTheBuild proves a build whose output or logs hold the BAORI_* canary fails with builder-env-read,
// and one holding the planted secret fails with builder-secret-read.
func TestCanariesFailTheBuild(t *testing.T) {
	cases := []struct {
		name string
		does func(env []string) outcome
		code string
	}{
		{"env in output", func(env []string) outcome {
			does := okOutcome()
			does.output[toolsFile] = env[0]
			return does
		}, CodeEnvRead},
		{"env in logs", func(env []string) outcome {
			does := okOutcome()
			does.logs = "postinstall read " + env[1]
			return does
		}, CodeEnvRead},
	}
	for _, one := range cases {
		docker := newStandin(RuntimeGVisor)
		docker.behave = func(name string, env []string) outcome {
			if strings.HasSuffix(name, "-proxy") {
				return outcome{}
			}
			return one.does(env)
		}
		if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); !codeIs(err, one.code) {
			t.Fatalf("%s got %v", one.name, err)
		}
	}
	secret, _ := newCanaries()
	if code, ok := secret.caught([]byte("x"), []byte("read "+secret.secret+" and "+secret.env)); !ok ||
		code != CodeSecretRead {
		t.Fatalf("the secret canary gave %s", code)
	}
}

// @obligation AC-28
// TestForeignHostFailsNamingTheHost proves a build the proxy refused a host for fails with builder-host-refused and a
// sentence naming that host, the registry and the fix, and a build killed for memory fails with builder-quota.
func TestForeignHostFailsNamingTheHost(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	docker.behave = func(name string, _ []string) outcome {
		if strings.HasSuffix(name, "-proxy") {
			return outcome{logs: `{"event":"builder-host-refused","host":"codeload.github.com:443"}` + "\n"}
		}
		return outcome{exit: 1}
	}
	b := fixture(t, docker, "a", "b")
	_, err := b.Build(t.Context(), release("a"), digestOf("a"))
	if !codeIs(err, CodeHostRefused) || !strings.Contains(err.Error(), "codeload.github.com:443") ||
		!strings.Contains(err.Error(), npmRegistry) {
		t.Fatalf("got %v", err)
	}
	docker.behave = func(string, []string) outcome { return outcome{exit: 137, oom: true} }
	if _, err := b.Build(t.Context(), release("b"), digestOf("b")); !codeIs(err, CodeQuota) {
		t.Fatalf("an out-of-memory build got %v", err)
	}
}

// @obligation AC-28
// TestBuilderNamesTheProxyByAddress proves the builder reaches the proxy by the proxy's address on the build's
// network, written to the builder's /etc/hosts under the name proxy: a sandbox under gVisor cannot use the engine's
// DNS server, so a build asking the proxy by name alone never reached it, and a host the proxy would refuse showed as
// builder-failed instead of builder-host-refused. A proxy with no address on the build's network fails the build.
func TestBuilderNamesTheProxyByAddress(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	if _, err := b.Build(t.Context(), release("a"), digestOf("a")); err != nil {
		t.Fatalf("build: %v", err)
	}
	host, _ := docker.creates(buildName("a"))["HostConfig"].(map[string]any)
	if hosts, _ := host["ExtraHosts"].([]any); len(hosts) != 1 || hosts[0] != "proxy:172.30.0.2" {
		t.Fatalf("the builder's hosts are %v, want the proxy by its address", host["ExtraHosts"])
	}
	docker = newStandin(RuntimeGVisor)
	docker.unaddressed = true
	b = fixture(t, docker, "a")
	if _, err := b.Build(t.Context(), release("a"), digestOf("a")); !codeIs(err, CodeFailed) {
		t.Fatalf("a proxy with no address got %v", err)
	}
}

// TestUnsafeOutputFailsTheBuild proves output with a link, without entries.json, or that cannot be read fails with
// builder-failed, and a source that is not stored or a digest out of shape is refused.
func TestUnsafeOutputFailsTheBuild(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	docker.behave = func(string, []string) outcome {
		return outcome{output: map[string]string{toolsFile: "{}"}}
	}
	b := fixture(t, docker, "a")
	if _, err := b.Build(t.Context(), release("a"), digestOf("a")); !codeIs(err, CodeFailed) {
		t.Fatalf("missing entries got %v", err)
	}
	link := &bytes.Buffer{}
	tw := tar.NewWriter(link)
	_ = tw.WriteHeader(&tar.Header{Name: ".baori/plans/x", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	_ = tw.Close()
	if _, err := readTree(link, ".baori/", wanted); err == nil {
		t.Fatal("a link was taken")
	}
	if _, err := readTree(strings.NewReader("not a tar"), ".baori/", wanted); err == nil {
		t.Fatal("a broken stream was taken")
	}
	for _, source := range []string{digestOf("never stored"), "sha256:short"} {
		if _, err := b.Build(t.Context(), release("a"), source); !codeIs(err, CodeFailed) {
			t.Fatalf("source %s got %v", source, err)
		}
	}
}

// TestEngineFailuresFailTheBuild proves a failing engine call at any step fails the build and leaves no scratch.
func TestEngineFailuresFailTheBuild(t *testing.T) {
	name := buildName("a")
	for _, fails := range []string{
		"POST /volumes", "POST /networks/create", createCall, "POST /networks/" + name + "/connect",
		"POST /containers/" + name + "-proxy/start", "PUT /containers/" + name, "POST /containers/" + name + "/start",
		"POST /containers/" + name + "/wait", "GET /containers/" + name + "/json", "GET /containers/" + name + "/logs",
		"GET /containers/" + name + "-proxy/logs", "GET /containers/" + name + "/archive", "POST /build",
	} {
		docker := newStandin(RuntimeGVisor)
		docker.fails = fails
		if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); err == nil {
			t.Fatalf("a failing %s gave no error", fails)
		}
		if _, ok := docker.volumes[name]; ok {
			t.Fatalf("a failing %s left its scratch", fails)
		}
	}
	docker := newStandin(RuntimeGVisor)
	docker.fails = "GET /info"
	if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); !codeIs(err,
		CodeSandboxMissing) {
		t.Fatalf("an engine that does not answer got %v", err)
	}
}

// TestCancelledRequestsLeaveTheQueue proves a waiting build and a joined request whose context ends stop waiting.
func TestCancelledRequestsLeaveTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		hold := make(chan struct{})
		docker.behave = func(string, []string) outcome {
			does := okOutcome()
			does.hold = hold
			return does
		}
		b := fixture(t, docker, "a", "b")
		b.gate = newGate(1, 8)
		go func() { _, _ = b.Build(t.Context(), release("a"), digestOf("a")) }()
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		errs := make(chan error)
		go func() {
			_, err := b.Build(ctx, release("b"), digestOf("b"))
			errs <- err
		}()
		go func() {
			_, err := b.Build(ctx, release("a"), digestOf("a"))
			errs <- err
		}()
		synctest.Wait()
		cancel()
		if first, second := <-errs, <-errs; first == nil || second == nil {
			t.Fatalf("got %v and %v", first, second)
		}
		close(hold)
		synctest.Wait()
	})
}
