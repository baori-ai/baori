package apply

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// stagedExecutor applies each action it is given and fails the one named failAt.
type stagedExecutor struct {
	failAt egret.Action
	calls  int
}

func (e *stagedExecutor) Apply(desired egret.DesiredState) []egret.Report {
	e.calls++
	reports := []egret.Report{}
	for _, action := range desired.Actions {
		if !action.OnList() {
			return []egret.Report{{Action: action, Code: egret.CodeActionOffList}}
		}
		if action == e.failAt {
			return append(reports, egret.Report{Action: action, Code: "engine-down"})
		}
		reports = append(reports, egret.Report{Action: action, Code: egret.CodeApplied})
	}
	return reports
}

// stagesOf runs a staging release with these actions through the pipeline, with the road's own Progress bound as
// the reporter as the connector binds it, and gives every stage observed state showed, in order, and the outcome.
func stagesOf(t *testing.T, exec *stagedExecutor, actions ...egret.Action) ([]road.Stage, road.Outcome) {
	t.Helper()
	f := newFixture(t)
	_ = f.store.MemoryStore.Save(egret.State{})
	f.pipeline.Executor = exec
	f.pipeline.ReleaseGate, f.pipeline.PolicyCheck = &releaseGate{}, policyCheck{}
	shown := []road.Stage{road.StageReceived}
	f.pipeline.Stage = func(environment, digest string, stage road.Stage) {
		if environment != env || digest != releaseDigest(5) {
			t.Errorf("a stage named %s %s", environment, digest)
		}
		shown = append(shown, stage)
	}
	up := f.upload(5, egret.RootRef{Serial: 1})
	up.Desired.Actions = actions
	outcome := f.run(up)
	return append(shown, outcome.Stage), outcome
}

// @obligation AC-67 PI-14
// TestAC67AStagingReleaseReportsEachStageInOrder: received, building, installing, starting, testing, then live.
func TestAC67AStagingReleaseReportsEachStageInOrder(t *testing.T) {
	exec := &stagedExecutor{}
	shown, outcome := stagesOf(t, exec, egret.ActionPull, egret.ActionVerifyImage, egret.ActionWriteConfig,
		egret.ActionReplace, egret.ActionHealth, egret.ActionReport)
	want := []road.Stage{
		road.StageReceived, road.StageBuilding, road.StageInstalling, road.StageStarting, road.StageTesting,
		road.StageLive,
	}
	if !slices.Equal(shown, want) || outcome.Code != "" || exec.calls != 4 {
		t.Fatalf("observed %v (%+v, %d calls), want %v", shown, outcome, exec.calls, want)
	}
}

// @obligation AC-67 PI-14
// TestAC67AFailedReleaseStopsAtTheStageItFailedIn: a health check that fails reports testing, then failed, and a
// stage is never reported after a later one.
func TestAC67AFailedReleaseStopsAtTheStageItFailedIn(t *testing.T) {
	exec := &stagedExecutor{failAt: egret.ActionHealth}
	shown, outcome := stagesOf(t, exec, egret.ActionPull, egret.ActionReplace, egret.ActionHealth,
		egret.ActionWriteConfig)
	want := []road.Stage{
		road.StageReceived, road.StageBuilding, road.StageStarting, road.StageTesting, road.StageFailed,
	}
	if !slices.Equal(shown, want) || outcome.Code != CodeRetry {
		t.Fatalf("observed %v (%+v), want %v", shown, outcome, want)
	}
	exec = &stagedExecutor{}
	shown, outcome = stagesOf(t, exec, egret.ActionPull, egret.Action("shell"))
	if !slices.Equal(shown, []road.Stage{road.StageReceived, road.StageFailed}) || exec.calls != 1 ||
		outcome.Code != egret.CodeActionOffList {
		t.Fatalf("an off-list action showed %v (%+v, %d calls), want nothing run", shown, outcome, exec.calls)
	}
}
