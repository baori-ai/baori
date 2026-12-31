package approved

import (
	"maps"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// keyFailedSteps holds, in the shows of an approval.requested event, the failed steps behind a false the guard did not
// trust. It sits only in the event, never in what the person approves, and the dot keeps it apart from a field of an
// author's show.
const keyFailedSteps = "baori.failedSteps"

// keyFalseNotTrusted holds, beside it, the sentence saying why the check in the plan did not settle a false.
const keyFalseNotTrusted = "baori.falseNotTrusted"

// ShowsWithReasons lays the reasons a false was not trusted over a copy of the shows, under keys no author's field has.
func ShowsWithReasons(approval store.Approval, failed []store.FailedStep) map[string]any {
	shows := map[string]any{}
	maps.Copy(shows, approval.Shows)
	if len(failed) > 0 {
		shows[keyFailedSteps] = shownFailures(failed)
	}
	if approval.FalseNotTrusted != "" {
		shows[keyFalseNotTrusted] = approval.FalseNotTrusted
	}
	return shows
}

// RequestText is what an approval's channels are told as it is asked: its title, its deadline, and why a false on its
// condition did not skip it.
func RequestText(s *plan.Step, approval store.Approval, failed []store.FailedStep) string {
	text := Text(s, approval.Path) + DeadlineWords(approval)
	if approval.FalseNotTrusted != "" {
		text += " (" + approval.FalseNotTrusted + ")"
	}
	if len(failed) == 0 {
		return text
	}
	paths := make([]string, 0, len(failed))
	for _, found := range failed {
		paths = append(paths, found.Path)
	}
	return text + " (a step in this run failed: " + strings.Join(paths, ", ") + ")"
}

func shownFailures(failed []store.FailedStep) []any {
	shown := make([]any, 0, len(failed))
	for _, found := range failed {
		shown = append(shown, map[string]any{"path": found.Path, "error": found.Error})
	}
	return shown
}
