package lessons

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
)

// MinIssueRuns is how many runs an issue must have before it is worth a lesson.
const MinIssueRuns = 3

type plan struct {
	kind    learning.Kind
	path    learning.Path
	target  string
	expects learning.Measure
	action  string
}

const targetKnowledge = "knowledge"

func data(action string) plan {
	return plan{learning.KindKnowledge, learning.PathData, targetKnowledge, learning.MeasureWorks, action}
}

func ticket(kind learning.Kind, expects learning.Measure, action string) plan {
	return plan{kind, learning.PathTicket, string(kind), expects, action}
}

func planFor(kind learning.SignalKind) (plan, bool) {
	plans := map[learning.SignalKind]plan{
		learning.SignalFailure: ticket(learning.KindSetup, learning.MeasureWorks,
			"find out why these runs failed and fix it"),
		learning.SignalHandOver:        data("teach the agent what a person answers here"),
		learning.SignalApproverChanged: data("teach the agent the value the approvers change it to"),
		learning.SignalFallback: ticket(learning.KindSkill, learning.MeasureWorks,
			"make the first choice work so the fallback is rare"),
		learning.SignalFailedCheck: ticket(learning.KindRule, learning.MeasureSafe,
			"make the step produce what the check wants"),
		learning.SignalCostAnomaly: ticket(learning.KindPrompt, learning.MeasureCosts,
			"find what made the cost jump and trim it"),
		learning.SignalSpeedAnomaly: ticket(learning.KindPrompt, learning.MeasureWorks, "find what made these runs slow"),
		learning.SignalOutOfScope:   data("tell the agent what to say to questions it does not cover"),
	}
	found, ok := plans[kind]
	return found, ok
}

func rolesOf(r signals.Result) []learning.RoleCount {
	kept := []learning.RoleCount{}
	for _, role := range r.Roles {
		if role.People >= 2 {
			kept = append(kept, role)
		}
	}
	return kept
}

func draftOf(agent string, issue learning.Issue, r signals.Result) (learning.Lesson, bool) {
	made, known := planFor(issue.Kind)
	if !known || issue.Count < MinIssueRuns {
		return learning.Lesson{}, false
	}
	text := fmt.Sprintf("%s: %s (%d of %d runs this week).", issue.Name, made.action, issue.Count, r.Numbers.Runs)
	return learning.Lesson{
		Agent: agent, Kind: made.kind, Path: made.path, Text: text, Target: made.target, Expects: made.expects,
		Evidence: learning.Evidence{
			Reason: string(issue.Kind), Rationale: fmt.Sprintf("%d runs showed %s", issue.Count, issue.Name),
			Runs: issue.Runs, Roles: rolesOf(r),
			Data: map[string]float64{"count": float64(issue.Count), "runs": float64(r.Numbers.Runs)},
		},
	}, true
}

// Drafts turns a scan's issues into lessons from templates that hold only the issue name (a kind with a code or a
// step path), counts and run ids, and one lesson for each AI step whose output never changed, which a rule could
// replace. A draft has no id, state or fingerprint until it is proposed.
func Drafts(agent string, r signals.Result) []learning.Lesson {
	drafts := []learning.Lesson{}
	for _, issue := range r.Issues {
		if made, ok := draftOf(agent, issue, r); ok {
			drafts = append(drafts, made)
		}
	}
	for _, stable := range r.Stable {
		drafts = append(drafts, learning.Lesson{
			Agent: agent, Kind: learning.KindAIStepToRule, Path: learning.PathTicket, Target: stable.Step,
			Expects: learning.MeasureCosts,
			Text: fmt.Sprintf("Step %s gave one output in %d runs: replace this AI step with a rule.", stable.Step,
				stable.Runs),
			Evidence: learning.Evidence{
				Reason: "ai-step-to-rule", Rationale: fmt.Sprintf("%d runs that ended well gave one output", stable.Runs),
				Runs: []string{}, Roles: []learning.RoleCount{}, Data: map[string]float64{"runs": float64(stable.Runs)},
			},
		})
	}
	return drafts
}
