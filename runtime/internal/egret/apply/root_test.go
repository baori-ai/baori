package apply

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

const signingKit = "../../../../packages/contract/conformance/signing"

func kitFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(signingKit, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("reading kit file %s: %v", name, err)
	}
	return data
}

func rootWith(t *testing.T, serial int, expires string) []byte {
	t.Helper()
	var file map[string]any
	if err := json.Unmarshal(kitFile(t, "roots/current.json"), &file); err != nil {
		t.Fatalf("reading the kit root: %v", err)
	}
	file["serial"], file["expires_at"] = serial, expires
	out, err := json.Marshal(file)
	if err != nil {
		t.Fatalf("writing a root: %v", err)
	}
	return out
}

func loadedRoot(t *testing.T, raw []byte) *TrustedRoot {
	t.Helper()
	root, err := keyless.LoadTrustedRoot(raw)
	if err != nil {
		t.Fatalf("loading a root: %v", err)
	}
	return root
}

// @obligation UE-13
// AC-17: a desired state may reference only a root no newer than the one in force; a newer reference waits for that
// root on the trusted-root road (trusted-root-older), and a saved root that does not read refuses every desired state.
// A root the road installed is in force for the next run.
func TestUE13ADesiredStateRunsOnlyUnderTheRootInForce(t *testing.T) {
	f := newFixture(t)
	f.pipeline.Root = loadedRoot(t, kitFile(t, "roots/current.json"))
	ref := egret.RootRef{Serial: 3}
	if got := f.run(f.upload(1, ref)); got.Code != string(dsse.CodeTrustedRootOlder) {
		t.Fatalf("got %+v, want trusted-root-older before the root is sent", got)
	}
	if err := f.pipeline.InstallRoot(rootWith(t, 3, "2028-11-25T00:00:00Z")); err != nil {
		t.Fatal(err)
	}
	if got := f.pipeline.CurrentRoot(); got == nil || got.Serial() != 3 {
		t.Fatalf("got %v, want the installed root in force", got)
	}
	if got := f.run(f.upload(2, ref)); got.Stage != road.StageLive {
		t.Fatalf("got %+v, want the run live under the installed root", got)
	}
	unreadableRoot(t, f)
}

// unreadableRoot proves a saved root that does not read refuses every run and leaves no root in force.
func unreadableRoot(t *testing.T, f *fixture) {
	t.Helper()
	if err := f.pipeline.InstallRoot([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if got := f.run(f.upload(3, egret.RootRef{Serial: 1})); got.Code != egret.ErrRootUnreadable.Code {
		t.Fatalf("got %+v, want trusted-root-unreadable", got)
	}
	if f.pipeline.CurrentRoot() != nil {
		t.Fatal("a saved root that does not read left a root in force")
	}
	f.store.fail = true
	if f.pipeline.CurrentRoot() != nil || f.pipeline.InstallRoot(nil) == nil {
		t.Fatal("a state that does not read gave or took a root")
	}
}

func TestTheShippedRootIsInForceWithNothingSaved(t *testing.T) {
	p := &Pipeline{}
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	if got := p.InForce(egret.State{}); got == nil || got.Serial() != shipped.Serial() {
		t.Fatalf("got %v, want the shipped root", got)
	}
	expired := loadedRoot(t, rootWith(t, 1, "2000-01-01T00:00:00Z"))
	p.Root = expired
	state := egret.State{TrustedRoot: rootWith(t, 1, "2000-01-01T00:00:00Z")}
	if got := p.rootCheck(state, egret.RootRef{Serial: 1}); got != "" {
		t.Fatalf("got %q, want an equal serial accepted", got)
	}
}

// @obligation AC-26
// TestAC26TheDeployPipelineChecksTheRootTheMainPipelineHolds proves a pipeline with Roots set, as the deploy route's
// is, checks a desired state against the root another pipeline installed: once the main pipeline holds a rotated root,
// a desired state naming it runs; with no root in force at all it is refused trusted-root-expired.
func TestAC26TheDeployPipelineChecksTheRootTheMainPipelineHolds(t *testing.T) {
	main := &Pipeline{Store: &egret.MemoryStore{}, Root: loadedRoot(t, kitFile(t, "roots/current.json"))}
	gate := newFixture(t)
	gate.pipeline.Root, gate.pipeline.Roots = main.Root, main.CurrentRoot
	ref := egret.RootRef{Serial: 3}
	if got := gate.run(gate.upload(1, ref)); got.Code != string(dsse.CodeTrustedRootOlder) {
		t.Fatalf("got %+v, want trusted-root-older before the main pipeline holds the root", got)
	}
	if err := main.InstallRoot(rootWith(t, 3, "2028-11-25T00:00:00Z")); err != nil {
		t.Fatal(err)
	}
	if got := gate.run(gate.upload(2, ref)); got.Stage != road.StageLive {
		t.Fatalf("got %+v, want the deploy live under the main pipeline's rotated root", got)
	}
	gate.pipeline.Roots = func() *TrustedRoot { return nil }
	if got := gate.run(gate.upload(3, ref)); got.Code != string(dsse.CodeTrustedRootExpired) {
		t.Fatalf("got %+v, want trusted-root-expired with no root in force", got)
	}
}
