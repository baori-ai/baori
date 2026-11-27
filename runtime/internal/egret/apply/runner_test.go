package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

func releaseDigest(n int64) string {
	return fmt.Sprintf("sha256:%064x", n)
}

// upload is a desired upload of the fixture's environment as the road handler hands it on.
func (f *fixture) upload(seq int64, ref egret.RootRef) road.DesiredUpload {
	f.t.Helper()
	desired := egret.DesiredState{
		Environment: env, ReleaseDigest: releaseDigest(seq), TrustedRootRef: ref,
		Actions: []egret.Action{egret.ActionReplace}, Freshness: f.fresh(seq), ContractVersion: egret.ContractVersion,
	}
	envelope := f.signAs(f.doc, "laptop", dsse.PayloadTypeC9DesiredState, desired)
	return road.DesiredUpload{
		Environment: env, Envelope: []byte(envelope), Desired: desired, ReleaseBundle: []byte("release"),
		ApprovalBundle: []byte("approval"),
	}
}

func (f *fixture) run(up road.DesiredUpload) road.Outcome {
	return f.pipeline.Desired().Run(context.Background(), up)
}

type policyCheck struct{ err error }

func (p policyCheck) Check(context.Context, egret.DesiredState) error { return p.err }

type releaseGate struct {
	err               error
	release, approval []byte
}

func (g *releaseGate) Admit(_ context.Context, _ egret.DesiredState, release, approval []byte) error {
	g.release, g.approval = release, approval
	return g.err
}

// @obligation UE-12
// AC-16: a laptop-signed desired state handed on by the road runs on staging with no Egret: the connector is not
// enrolled, the gate gets the upload's bundles, the executor runs it and it goes live; the desired mark advances and a
// live try resets the failed-try count.
func TestUE12ARoadDesiredStateRunsWithNoEgret(t *testing.T) {
	f := newFixture(t)
	_ = f.store.MemoryStore.Save(egret.State{})
	gate := &releaseGate{}
	tries := &road.FakeTryCounter{}
	_, _ = tries.Failed(context.Background(), env)
	f.pipeline.ReleaseGate, f.pipeline.PolicyCheck, f.pipeline.Tries = gate, policyCheck{}, tries
	up := f.upload(4, egret.RootRef{Serial: 1})
	if got := f.run(up); got.Stage != road.StageLive || got.Code != "" || got.Pending {
		t.Fatalf("got %+v, want live", got)
	}
	if len(f.exec.ran) != 1 || string(gate.release) != "release" || string(gate.approval) != "approval" {
		t.Fatalf("ran %d, gate got %q %q", len(f.exec.ran), gate.release, gate.approval)
	}
	state := f.state()
	if state.Desired.Seq != 4 || Current(f.store).ReleaseDigest != up.Desired.ReleaseDigest {
		t.Fatalf("got mark %+v, want the run held", state.Desired)
	}
	if n, _ := tries.Count(context.Background(), env); n != 0 {
		t.Fatalf("got %d failed tries after a live run, want 0", n)
	}
}

type refusedRun struct {
	name string
	edit func(*fixture, *road.DesiredUpload)
	want road.Outcome
}

func refusedRuns() []refusedRun {
	return []refusedRun{
		{
			name: "contract", edit: func(_ *fixture, up *road.DesiredUpload) { up.Desired.ContractVersion = "2" },
			want: road.Outcome{Stage: road.StageFailed, Code: egret.ErrContractVersion.Code},
		},
		{
			name: "environment", edit: func(_ *fixture, up *road.DesiredUpload) { up.Desired.Environment = "other" },
			want: road.Outcome{Stage: road.StageFailed, Code: CodeEnvironment},
		},
		{name: "policy", edit: func(f *fixture, _ *road.DesiredUpload) {
			f.pipeline.PolicyCheck = policyCheck{err: chain.Refuse("release-outside-policy")}
		}, want: road.Outcome{Stage: road.StageFailed, Code: "release-outside-policy"}},
		{name: "go live", edit: func(f *fixture, _ *road.DesiredUpload) {
			f.pipeline.ReleaseGate = &releaseGate{err: chain.Refuse(chain.CodeGoLiveNoPasskey)}
		}, want: road.Outcome{Stage: road.StageReceived, Code: chain.CodeGoLiveNoPasskey, Pending: true}},
		{name: "unnamed", edit: func(f *fixture, _ *road.DesiredUpload) {
			f.pipeline.ReleaseGate = &releaseGate{err: errors.New("disk")}
		}, want: road.Outcome{Stage: road.StageFailed, Code: CodeRetry}},
	}
}

// @obligation UE-12
// A refusal before the executor: another contract version, another environment, a policy check refusal or a gate
// refusal fails the run with its code, counted; a production release waiting for its Go live confirmation is pending
// at received; nothing runs.
func TestUE12ARefusedRunNeverReachesTheExecutor(t *testing.T) {
	for _, c := range refusedRuns() {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			up := f.upload(2, egret.RootRef{Serial: 1})
			c.edit(f, &up)
			if got := f.run(up); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
			if len(f.exec.ran) != 0 {
				t.Fatal("a refused desired state reached the executor")
			}
		})
	}
	f := newFixture(t)
	f.store.fail = true
	if got := f.run(f.upload(1, egret.RootRef{Serial: 1})); got.Code != chain.CodeStateNotWritable {
		t.Fatalf("got %+v, want state-not-writable", got)
	}
}

// @obligation UE-22
// FR-23: a failed try of a non-production environment is counted; a lasting executor refusal fails with its code,
// counted under action; production tries are never counted.
func TestUE12AFailedTryIsCountedOutsideProduction(t *testing.T) {
	f := newFixture(t)
	tries := &road.FakeTryCounter{}
	f.pipeline.Tries = tries
	f.exec.code = "engine-down"
	passing := road.Outcome{Stage: road.StageFailed, Code: CodeRetry}
	if got := f.run(f.upload(1, egret.RootRef{Serial: 1})); got != passing {
		t.Fatalf("got %+v, want a passing failure", got)
	}
	f.exec.code = egret.CodeActionOffList
	if got := f.run(f.upload(2, egret.RootRef{Serial: 1})); got.Code != egret.CodeActionOffList {
		t.Fatalf("got %+v, want action-off-list", got)
	}
	if n, _ := tries.Count(context.Background(), env); n != 2 || !slices.Equal(f.record.refusals,
		[]string{ClassAction + ":" + egret.CodeActionOffList}) {
		t.Fatalf("got %d tries and %v, want 2 and one action refusal", n, f.record.refusals)
	}
	f.pipeline.Environment = "production"
	up := f.upload(3, egret.RootRef{Serial: 1})
	up.Desired.Environment = "production"
	f.run(up)
	if n, _ := tries.Count(context.Background(), "production"); n != 0 {
		t.Fatalf("got %d production tries, want none counted", n)
	}
}

// @obligation UE-16
// AC-21: a release that went live is kept, on disk with a Dir, and runs again with no gate for a rollback; a release
// never run, one of another environment or a broken file is not held. At most ten are kept.
func TestUE16ARollbackRerunsAKeptReleaseWithNoGate(t *testing.T) {
	f := newFixture(t)
	f.pipeline.Dir = t.TempDir()
	first := f.upload(1, egret.RootRef{Serial: 1})
	f.run(first)
	for seq := int64(2); seq <= 12; seq++ {
		f.run(f.upload(seq, egret.RootRef{Serial: 1}))
	}
	f.pipeline.ReleaseGate = &releaseGate{err: chain.Refuse("release-outside-policy")}
	restarted := &Pipeline{Store: f.store, Executor: f.exec, Clock: f.clock, Environment: env, Dir: f.pipeline.Dir}
	digest := releaseDigest(11)
	got, held := restarted.Desired().Rerun(context.Background(), env, digest)
	if !held || got.Stage != road.StageLive || Current(f.store).ReleaseDigest != digest {
		t.Fatalf("got %+v held %v, want the kept release live again", got, held)
	}
	if _, held := restarted.Desired().Rerun(context.Background(), "other", digest); held {
		t.Fatal("a release of another environment was rerun")
	}
	if _, held := restarted.Desired().Rerun(context.Background(), env, "sha256:"+string(make([]byte, 0))); held {
		t.Fatal("a malformed digest was rerun")
	}
	keptOnDisk(t, restarted, digest)
	memory := newFixture(t)
	memory.run(memory.upload(1, egret.RootRef{Serial: 1}))
	memory.store.fail = true
	if got, held := memory.pipeline.Desired().Rerun(context.Background(), env, releaseDigest(1)); !held ||
		got.Code != chain.CodeStateNotWritable {
		t.Fatalf("got %+v, want state-not-writable", got)
	}
}

// keptOnDisk proves at most ten releases are kept on disk and a broken kept file is not rerun.
func keptOnDisk(t *testing.T, p *Pipeline, digest string) {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(p.Dir, keptFolder))
	if len(entries) != keptReleases {
		t.Fatalf("got %d kept releases, want %d", len(entries), keptReleases)
	}
	_ = os.WriteFile(filepath.Join(p.Dir, keptFolder, fileOf(digest)), []byte("x"), 0o600)
	if _, held := p.Desired().Rerun(context.Background(), env, digest); held {
		t.Fatal("a broken kept file was rerun")
	}
}
