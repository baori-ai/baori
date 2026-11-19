package scale

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Judge reads the three runs as acceptance tests 4, 5, 6, 7, 8, 16 and 20.
func Judge(loops []Loop, ordered, shuffled, restarted Life) []Check {
	differ := differing(loops, ordered, shuffled)
	repeated := RepeatedActions(restarted.Events)
	lost := LostAnswers(ordered, shuffled)
	return []Check{
		LanesCheck(differ, ordered, shuffled),
		ReduceCheck(loops, differ),
		ActionsCheck(repeated, restarted),
		RestartCheck(loops, ordered, restarted),
		{Acceptance: "8", Status: Skipped, Reason: "INDEX.md against the run database is proved by " +
			"test/run-folder-acceptance.test.ts; the scale mode does not read run folders"},
		HiddenCheck(differ, repeated, lost, ordered),
		{Acceptance: "20", Status: Skipped, Reason: "a knowledge sync is not an agent's loop; acceptance 20 " +
			"is test/sync-run-acceptance.test.ts"},
	}
}

// LanesCheck is acceptance 4: the run shuffled in lanes gives the in-order result within the time limit.
func LanesCheck(differ []string, ordered, shuffled Life) Check {
	switch {
	case ordered.Run.Status != store.RunCompleted:
		return Check{Acceptance: "4", Status: Fail, Reason: "the run in order ended " + ordered.Run.Status}
	case len(differ) > 0:
		return failedIf("4", differ, "", "hidden dependency between the items of loop ")
	case shuffled.Took > TimeLimit:
		return Check{Acceptance: "4", Status: Fail, Reason: fmt.Sprintf(
			"lanes took %s, more than %s", shuffled.Took.Round(time.Second), TimeLimit)}
	}
	return Check{Acceptance: "4", Status: Pass, Reason: fmt.Sprintf(
		"lanes shuffled match the in-order result in %s", shuffled.Took.Round(time.Millisecond))}
}

// ReduceCheck is acceptance 5: a reduce gives the in-order result in lanes too.
func ReduceCheck(loops []Loop, differ []string) Check {
	for _, l := range loops {
		if l.Reduce {
			return failedIf("5", only(differ, l.Path), "a reduce ran one item at a time and gave the in-order "+
				"result", "a reduce gave another result in lanes: ")
		}
	}
	return Check{Acceptance: "5", Status: Skipped, Reason: "the agent has no reduce loop"}
}

// notKilled is why acceptance 6 and 7 are skipped when the run ended before the guard could be killed mid-batch.
func notKilled() string {
	return fmt.Sprintf("the run ended before any loop kept a checkpoint with items still to go, so the guard "+
		"was never killed mid-batch; a loop checkpoints every %d items or %s under test-fast, so give it more items",
		loop.BatchCap, testFastEvery())
}

func testFastEvery() time.Duration {
	fast, _ := slice.ProfileNamed(slice.ProfileTestFast)
	return fast.CheckpointEvery
}

// ActionsCheck is acceptance 6: after a kill mid-batch that came after an outside action was sent, no action is sent
// twice. Without such a kill nothing was tested, so it is skipped saying why.
func ActionsCheck(repeated []string, restarted Life) Check {
	switch {
	case !restarted.Killed:
		return Check{Acceptance: "6", Status: Skipped, Reason: notKilled()}
	case restarted.SentBefore == 0:
		return Check{Acceptance: "6", Status: Skipped, Reason: "the run had sent no outside action " +
			"when the guard was killed mid-batch, so none could be sent twice"}
	}
	return failedIf("6", repeated, fmt.Sprintf("killed mid-batch after %d outside actions, the run sent none twice",
		restarted.SentBefore), "repeated action after the forced restart at ")
}

// RestartCheck is acceptance 7: killed mid-batch, the run continues from its last checkpoint to the in-order result.
func RestartCheck(loops []Loop, ordered, restarted Life) Check {
	if !restarted.Killed {
		return Check{Acceptance: "7", Status: Skipped, Reason: notKilled()}
	}
	if restarted.Run.Status != store.RunCompleted {
		return Check{Acceptance: "7", Status: Fail, Reason: "after the forced restart the run ended " +
			restarted.Run.Status}
	}
	return failedIf("7", differing(loops, ordered, restarted), "killed mid-batch, the run continued from its "+
		"last checkpoint to the in-order result", "after the forced restart a different result in loop ")
}

// HiddenCheck is acceptance 16: no hidden dependency, no repeated action and no lost early ticket answer.
func HiddenCheck(differ, repeated, lost []string, ordered Life) Check {
	var found []string
	for _, path := range differ {
		found = append(found, "hidden dependency in loop "+path)
	}
	for _, path := range repeated {
		found = append(found, "repeated action at "+path)
	}
	for _, path := range lost {
		found = append(found, "lost early ticket answer at "+path)
	}
	if len(found) > 0 {
		return Check{Acceptance: "16", Status: Fail, Reason: joined(found)}
	}
	reason := "no hidden dependency and no repeated action"
	if len(ordered.Answers) > 0 {
		reason += "; every ticket answer given early and twice was applied once"
	}
	return Check{Acceptance: "16", Status: Pass, Reason: reason}
}

func failedIf(n string, found []string, passed, failure string) Check {
	if len(found) == 0 {
		return Check{Acceptance: n, Status: Pass, Reason: passed}
	}
	return Check{Acceptance: n, Status: Fail, Reason: failure + joined(found)}
}

func joined(found []string) string {
	out := ""
	for i, f := range found {
		if i > 0 {
			out += ", "
		}
		out += f
	}
	return out
}

func only(found []string, path string) []string {
	for _, f := range found {
		if f == path {
			return []string{f}
		}
	}
	return nil
}

// differing names the loops whose outputs differ between two runs.
func differing(loops []Loop, a, b Life) []string {
	var found []string
	for _, l := range loops {
		if a.Loops[l.Path] != b.Loops[l.Path] {
			found = append(found, l.Path)
		}
	}
	return found
}

// RepeatedActions names each step that sent an outside action under more than one operation: one action sent
// twice, which a provider takes as two. A retry under the same operation is the same action.
func RepeatedActions(stream []store.Event) []string {
	operations := map[string]map[string]bool{}
	for _, event := range stream {
		if event.Name != events.NameWriteSent {
			continue
		}
		path := stepPathOf(event.Value["step"])
		operation := fmt.Sprint(event.Value["operationId"])
		if operations[path] == nil {
			operations[path] = map[string]bool{}
		}
		operations[path][operation] = true
	}
	var found []string
	for path, sent := range operations {
		if len(sent) > 1 {
			found = append(found, path)
		}
	}
	sort.Strings(found)
	return found
}

func stepPathOf(value any) string {
	var ref events.StepRef
	data, _ := json.Marshal(value)
	_ = json.Unmarshal(data, &ref)
	return ref.Path
}

// LostAnswers names each slow step whose early answer was lost: the run still waits on it, or no answer was kept.
func LostAnswers(lives ...Life) []string {
	var found []string
	for _, life := range lives {
		applied := map[string]int{}
		for _, a := range life.Answers {
			if a.Applied {
				applied[a.Path]++
			} else if _, seen := applied[a.Path]; !seen {
				applied[a.Path] = 0
			}
		}
		for path, n := range applied {
			if n != 1 || life.Run.Status == store.RunWaiting {
				found = append(found, path)
			}
		}
	}
	sort.Strings(found)
	return found
}
