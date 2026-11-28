package apply

import (
	"github.com/baori-ai/baori/runtime/internal/egret"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// StageReporter is told each progress stage a release on the road reaches while it runs (I24): building, installing,
// starting, then testing. The road handler reports received before and live or failed after; road.Progress.Set is
// the one the connector binds, so observed state shows each stage in order.
type StageReporter func(environment, releaseDigest string, stage road.Stage)

// stageOf is the progress stage an action belongs to.
func stageOf(action egret.Action) road.Stage {
	switch action {
	case egret.ActionPull, egret.ActionVerifyImage:
		return road.StageBuilding
	case egret.ActionWriteConfig, egret.ActionWritePolicy:
		return road.StageInstalling
	case egret.ActionStart, egret.ActionStop, egret.ActionReplace, egret.ActionDrain:
		return road.StageStarting
	case egret.ActionHealth, egret.ActionReport:
		return road.StageTesting
	}
	return road.StageTesting
}

// stageRank orders the stages a run passes through, so a stage is never reported after a later one.
func stageRank(stage road.Stage) int {
	for rank, known := range []road.Stage{
		road.StageBuilding, road.StageInstalling, road.StageStarting, road.StageTesting,
	} {
		if known == stage {
			return rank
		}
	}
	return -1
}

// applyInStages runs a desired state through the executor one stage at a time, telling the reporter each stage as it
// starts, and gives every report. The whole list is checked first, as the executor does, so a list with an action off
// the closed list runs nothing and is refused the same way; a stage whose action fails stops the run there.
func (p *Pipeline) applyInStages(desired egret.DesiredState) []egret.Report {
	for _, action := range desired.Actions {
		if !action.OnList() {
			return p.Executor.Apply(desired)
		}
	}
	var reports []egret.Report
	reached := -1
	for _, group := range stageGroups(desired.Actions) {
		if rank := stageRank(stageOf(group[0])); rank > reached {
			reached = rank
			p.Stage(desired.Environment, desired.ReleaseDigest, stageOf(group[0]))
		}
		part := desired
		part.Actions = group
		ran := p.Executor.Apply(part)
		reports = append(reports, ran...)
		for _, report := range ran {
			if report.Code != egret.CodeApplied {
				return reports
			}
		}
	}
	return reports
}

// stageGroups splits actions into runs of neighbours of the same stage, in order.
func stageGroups(actions []egret.Action) [][]egret.Action {
	var groups [][]egret.Action
	for _, action := range actions {
		last := len(groups) - 1
		if last >= 0 && stageOf(groups[last][0]) == stageOf(action) {
			groups[last] = append(groups[last], action)
			continue
		}
		groups = append(groups, []egret.Action{action})
	}
	return groups
}
