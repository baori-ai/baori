package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// servedParts builds what servePublic serves exactly as wire does, with a server origin set.
func servedParts(t *testing.T) public {
	t.Helper()
	one := newSigningKey(t)
	file, bundle := writeFiles(t, signed(t, policyWith(1, "", one), one))
	dir := t.TempDir()
	values := map[string]string{
		dirSetting: dir, "BAORI_TRUST_POLICY_FILE": file, "BAORI_TRUST_POLICY_BUNDLE_FILE": bundle,
		originSetting: serverOrigin, feedSetting: filepath.Join(dir, "feed.json"),
	}
	env := envFrom(values)
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context()}
	parts, err := w.chainOf(env, dir)
	if err != nil {
		t.Fatal(err)
	}
	roads, err := w.roadOf(env, dir, parts)
	if err != nil {
		t.Fatal(err)
	}
	s := egret.Settings{Env: env, Store: &egret.MemoryStore{}, Environment: stagingEnv}
	pipe, _, err := w.pipeline(s, egret.Pinned{}, parts, roads)
	if err != nil {
		t.Fatal(err)
	}
	return public{chain: parts, road: roads, pipe: pipe, settings: s}
}

// @obligation UE-37
// @obligation AC-51
// TestUE37TheServedWiringHasNoNilSeamAndNoFake proves the parts servePublic serves are all real: the wiring as wire
// builds it passes, and a seam left nil, a seams fake in its place, a missing road or pipeline, or no server passkey
// while an origin is set each stop the public address before it serves.
//
//nolint:funlen // one table of broken wirings
func TestUE37TheServedWiringHasNoNilSeamAndNoFake(t *testing.T) {
	on := servedParts(t)
	if err := checkWired(on); err != nil {
		t.Fatalf("the real wiring was refused: %v", err)
	}
	cases := map[string]func(*public) string{
		"a nil seam": func(p *public) string {
			p.pipe.ReleaseGate = nil
			return "pipeline.ReleaseGate"
		},
		"a fake seam": func(p *public) string {
			p.pipe.Tries = &seams.FakeTryCounter{}
			return "pipeline.Tries is a fake"
		},
		"a nil store": func(p *public) string {
			p.chain.ledger = nil
			return "chain.ledger"
		},
		"no passkey with an origin": func(p *public) string {
			p.road.passkeys = nil
			return "road.passkeys"
		},
		"no road": func(p *public) string {
			p.road = nil
			return "missing"
		},
	}
	for name, edit := range cases {
		broken := servedParts(t)
		want := edit(&broken)
		err := checkWired(broken)
		if !errors.Is(err, errNotWired) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s gave %v, want %q", name, err, want)
		}
	}
	bare := servedParts(t)
	bare.road.passkeys, bare.road.origin = nil, ""
	if err := checkWired(bare); err != nil {
		t.Fatalf("no origin and no passkey was refused: %v", err)
	}
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context(), listen: listenTCP}
	broken := servedParts(t)
	broken.pipe.Executor = nil
	if err := w.servePublic(loopbackAddr, broken); !errors.Is(err, errNotWired) {
		t.Fatalf("serving a broken wiring gave %v", err)
	}
}

// @obligation AC-67 PI-14
// TestAC67TheWiredPipelineReportsEachStageToObservedState: the stage the wired apply pipeline reports lands in the
// observed state the road serves, one after another, so a staging release reads received, building, installing,
// starting, testing, then live.
func TestAC67TheWiredPipelineReportsEachStageToObservedState(t *testing.T) {
	on := servedParts(t)
	sources := on.road.sourcesOf(on.settings.Env, on.chain, on.pipe)
	order := []seams.Stage{
		seams.StageReceived, seams.StageBuilding, seams.StageInstalling, seams.StageStarting, seams.StageTesting,
		seams.StageLive,
	}
	for _, stage := range order {
		on.pipe.Stage(stagingEnv, "sha256:release", stage)
		blocks := sources.Stages(t.Context())
		if len(blocks) != 1 || blocks[0].Stage != string(stage) || blocks[0].Environment != stagingEnv {
			t.Fatalf("after %s the observed state reads %+v", stage, blocks)
		}
	}
}
