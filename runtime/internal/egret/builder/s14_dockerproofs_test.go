//go:build dockerproofs && s14

package builder

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// s14Result is what TestSpikeS14 writes to BAORI_TEST_S14_RESULT for scripts/spike-s14.mjs: the runtime asked for,
// its arguments, the runtime the sandbox really landed on, each probe and whether the running agent and the previous
// release came through.
type s14Result struct {
	Runtime          string     `json:"runtime"`
	RuntimeArgs      []string   `json:"runtime_args"`
	Landed           string     `json:"landed"`
	Probes           []s14Probe `json:"probes"`
	AgentUndisturbed bool       `json:"agent_undisturbed"`
	PreviousKept     bool       `json:"previous_release_kept"`
}

// s14Probe is one escape the malicious postinstall tried: the code S14 wants, the code the build got and whether the
// sandbox held.
type s14Probe struct {
	Probe string `json:"probe"`
	Want  string `json:"want"`
	Got   string `json:"got"`
	Held  bool   `json:"held"`
}

// landedOn runs dmesg in a sandbox with the configured runtime: gVisor answers with its own boot lines, runc does
// not, so a runtime registered under the name runsc that is really runc is caught.
func landedOn(t *testing.T, p *proof) string {
	t.Helper()
	ctx := t.Context()
	box := p.builder.sandbox("baori-s14-landed", "", canaries{}, "verify")
	box.Cmd = []string{"dmesg"}
	_ = p.docker.Remove(ctx, box.Name)
	id, err := p.docker.Create(ctx, box)
	if err != nil {
		t.Fatalf("creating the runtime check: %v", err)
	}
	defer func() { _ = p.docker.Remove(context.WithoutCancel(ctx), id) }()
	if err := p.docker.Start(ctx, id); err != nil {
		t.Fatalf("starting the runtime check: %v", err)
	}
	_, _ = p.docker.Wait(ctx, id)
	logs, _ := p.docker.Logs(ctx, id)
	if strings.Contains(string(logs), "gVisor") {
		return RuntimeGVisor
	}
	return runtimeRunc
}

// startAgent starts a stand-in running agent beside the builds, on the default runtime.
func startAgent(t *testing.T, p *proof) string {
	t.Helper()
	ctx := t.Context()
	_ = p.docker.Remove(ctx, "baori-s14-agent")
	id, err := p.docker.Create(ctx, engine.Sandbox{
		Name: "baori-s14-agent", Image: p.builder.cfg.Image, User: builderUser, Network: "none",
		Cmd: []string{"node", "-e", "setInterval(() => {}, 1 << 30)"},
	})
	if err != nil {
		t.Fatalf("creating the stand-in agent: %v", err)
	}
	t.Cleanup(func() { _ = p.docker.Remove(context.WithoutCancel(ctx), id) })
	if err := p.docker.Start(ctx, id); err != nil {
		t.Fatalf("starting the stand-in agent: %v", err)
	}
	return id
}

// @obligation AC-26
// TestSpikeS14 runs the malicious postinstall in the real sandbox: it must land on gVisor (a run on runc fails
// closed), every escape must fail with its code, the running agent must keep running and the previous release's
// image must stay. The result is written for scripts/spike-s14.mjs.
func TestSpikeS14(t *testing.T) {
	p := newProof(t)
	result := s14Result{Runtime: p.builder.cfg.Runtime, Probes: []s14Probe{}}
	t.Cleanup(func() { writeS14(t, result) })
	info, err := p.docker.Info(t.Context())
	if err != nil {
		t.Fatalf("the Docker engine did not answer: %v", err)
	}
	if _, ok := info.Runtimes[result.Runtime]; !ok {
		t.Fatalf("fail closed: the engine has no %s runtime", result.Runtime)
	}
	result.RuntimeArgs = info.Runtimes[result.Runtime].RuntimeArgs
	if result.Landed = landedOn(t, p); result.Landed != RuntimeGVisor {
		t.Fatalf("fail closed: the sandbox landed on %s, not gVisor", result.Landed)
	}
	agent := startAgent(t, p)
	previous, err := p.builder.Build(t.Context(), release("previous"), p.probeSource(t, "release"))
	if err != nil {
		t.Fatalf("the previous release did not build: %v", err)
	}
	result.Probes = runProbes(t, p)
	state, err := p.docker.Inspect(t.Context(), agent)
	result.AgentUndisturbed = err == nil && state.Running
	_, err = Layouts{Docker: p.docker}.Read(t.Context(), previous.Image)
	result.PreviousKept = err == nil
	if !result.AgentUndisturbed || !result.PreviousKept {
		t.Fatalf("agent undisturbed %t, previous release kept %t", result.AgentUndisturbed, result.PreviousKept)
	}
}

// runProbes builds each escape probe and records what it got; a probe that did not hold fails the test.
func runProbes(t *testing.T, p *proof) []s14Probe {
	t.Helper()
	probes := []s14Probe{}
	for _, one := range escapes() {
		_, err := p.builder.Build(t.Context(), release(one.probe), p.probeSource(t, one.probe))
		got := "built"
		if err != nil {
			got = codeOf(err)
		}
		probes = append(probes, s14Probe{Probe: one.probe, Want: one.code, Got: got, Held: got == one.code})
		if got != one.code {
			t.Errorf("the %s probe got %s, want %s", one.probe, got, one.code)
		}
	}
	return probes
}

func writeS14(t *testing.T, result s14Result) {
	t.Helper()
	path := os.Getenv("BAORI_TEST_S14_RESULT")
	if path == "" {
		return
	}
	encoded, _ := json.MarshalIndent(result, "", "  ")
	if err := os.WriteFile(path, append(encoded, '\n'), 0o600); err != nil { //nolint:gosec // the harness names it
		t.Errorf("writing the S14 result: %v", err)
	}
}
