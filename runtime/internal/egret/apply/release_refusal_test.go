package apply

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// keepingRecorder is a recorder that also keeps the releases it is told of.
type keepingRecorder struct {
	recorder
	releases []string
}

func (k *keepingRecorder) RefusedRelease(environment, release, code string) {
	k.releases = append(k.releases, environment+"|"+release+"|"+code)
}

// @obligation AC-13
// TestAC13EveryRefusalOfAReleaseIsRecordedWithItsCode proves a release refused by the contract version, the
// environment, the policy check, the release gate or the executor is told to a recorder that keeps releases, with its
// environment, digest and code; a release waiting on Go live and an upload that goes live are not.
//
//nolint:funlen // one table of refusals, read top to bottom
func TestAC13EveryRefusalOfAReleaseIsRecordedWithItsCode(t *testing.T) {
	cases := []struct {
		name string
		edit func(*fixture, *road.DesiredUpload)
		want string
	}{
		{"contract", func(_ *fixture, up *road.DesiredUpload) {
			up.Desired.ContractVersion = "2"
		}, egret.ErrContractVersion.Code},
		{"environment", func(_ *fixture, up *road.DesiredUpload) { up.Desired.Environment = "other" }, CodeEnvironment},
		{"policy", func(f *fixture, _ *road.DesiredUpload) {
			f.pipeline.PolicyCheck = policyCheck{err: chain.Refuse("release-not-in-policy")}
		}, "release-not-in-policy"},
		{"gate", func(f *fixture, _ *road.DesiredUpload) {
			f.pipeline.ReleaseGate = &releaseGate{err: chain.Refuse("release-not-approved")}
		}, "release-not-approved"},
		{"action", func(f *fixture, _ *road.DesiredUpload) { f.exec.code = egret.CodeImageRefused }, egret.CodeImageRefused},
		{"go live", func(f *fixture, _ *road.DesiredUpload) {
			f.pipeline.ReleaseGate = &releaseGate{err: chain.Refuse(chain.CodeGoLiveNoPasskey)}
		}, ""},
		{"no code", func(f *fixture, _ *road.DesiredUpload) {
			f.pipeline.ReleaseGate = &releaseGate{err: errors.New("disk")}
		}, ""},
		{"live", func(*fixture, *road.DesiredUpload) {}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			keeper := &keepingRecorder{}
			f.pipeline.Record = keeper
			up := f.upload(2, egret.RootRef{Serial: 1})
			c.edit(f, &up)
			f.run(up)
			want := []string(nil)
			if c.want != "" {
				want = []string{up.Desired.Environment + "|" + releaseDigest(2) + "|" + c.want}
			}
			if len(keeper.releases) != len(want) || (len(want) == 1 && keeper.releases[0] != want[0]) {
				t.Fatalf("got %v, want %v", keeper.releases, want)
			}
		})
	}
}

// @obligation AC-14
// TestAC14ARecorderWithoutReleasesStillCountsRefusals proves a plain Recorder, one that cannot keep releases, counts
// every refusal as before and nothing panics, and so does a pipeline with no recorder.
func TestAC14ARecorderWithoutReleasesStillCountsRefusals(t *testing.T) {
	f := newFixture(t)
	up := f.upload(2, egret.RootRef{Serial: 1})
	up.Desired.ContractVersion = "2"
	f.run(up)
	if len(f.record.refusals) != 1 || f.record.refusals[0] != ClassDocument+":"+egret.ErrContractVersion.Code {
		t.Fatalf("got %v, want one document refusal", f.record.refusals)
	}
	f.pipeline.Record = nil
	if got := f.run(up); got.Code != egret.ErrContractVersion.Code {
		t.Fatalf("got %+v with no recorder", got)
	}
}
