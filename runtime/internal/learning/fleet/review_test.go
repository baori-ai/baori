package fleet_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/fleet"
)

type numbers struct {
	rows  []learning.Numbers
	calls int
	err   error
}

func (n *numbers) Fleet(context.Context, string, string) ([]learning.Numbers, error) {
	n.calls++
	return n.rows, n.err
}

type opens struct {
	list  []learning.Lesson
	calls int
	err   error
}

func (o *opens) OpenLessons(context.Context, string) ([]learning.Lesson, error) {
	o.calls++
	return o.list, o.err
}

type profiles struct {
	list []fleet.Profile
	err  error
}

func (p profiles) Profiles(context.Context, string) ([]fleet.Profile, error) { return p.list, p.err }

func row(agent, week string, runs, succeeded, outOfScope int, partial bool) learning.Numbers {
	return learning.Numbers{
		Agent: agent, Week: week, Runs: runs, Succeeded: succeeded, Partial: partial,
		Signals: map[learning.SignalKind]int{learning.SignalOutOfScope: outOfScope},
	}
}

func lesson(agent, text string, count float64) learning.Lesson {
	return learning.Lesson{
		Agent: agent, Target: policies, Text: text,
		Evidence: learning.Evidence{Data: map[string]float64{"count": count}},
	}
}

func manyTools(n int) []string {
	tools := make([]string, n)
	for i := range tools {
		tools[i] = "t" + string(rune('a'+i))
	}
	return tools
}

const (
	idle      = "idle"
	caller    = "caller"
	boss      = "boss"
	slowAgent = "slow"
)

func weeklyRows() *numbers {
	return &numbers{rows: []learning.Numbers{
		row(slowAgent, "2026-W47", 100, 40, 0, false), row(slowAgent, "2026-W46", 100, 50, 3, true),
		row("steady", "2026-W47", 100, 99, 0, false),
		row("asker", "2026-W47", 50, 49, 4, false), row("lost", "2026-W47", 20, 20, 3, false),
		row(idle, "2026-W47", 1, 1, 0, false),
		row("twin1", "2026-W47", 30, 30, 0, false), row("twin2", "2026-W47", 25, 25, 0, false),
		row("big", "2026-W47", 60, 59, 0, false),
	}}
}

func openLessons() *opens {
	return &opens{list: []learning.Lesson{
		lesson(slowAgent, "Refunds are allowed after 30 days.", 8),
		lesson("steady", "Never refunds are allowed after 30 days.", 2),
		lesson("big", "Refund within 14 days", 1), lesson("twin1", "refund   within 14 DAYS", 1),
	}}
}

func fleetProfiles() profiles {
	same := []string{"a", "b", "c", "d", "e"}
	return profiles{list: []fleet.Profile{
		{Agent: idle},
		{Agent: caller, Calls: []string{idle}},
		{Agent: boss, Calls: []string{idle, slowAgent}},
		{Agent: "twin1", Tools: same},
		{Agent: "twin2", Tools: same},
		{Agent: "big", Tools: manyTools(fleet.SplitTools + 1)},
		{Agent: slowAgent},
	}}
}

func reviewOf(top int, rows *numbers, open *opens) (fleet.Review, error) {
	return fleet.Reviewer{Numbers: rows, Open: open, Profiles: fleetProfiles(), Top: top}.Run(
		context.Background(), tenant, "2026-W44")
}

func expectRemovalDependents(t *testing.T, proposals []fleet.Proposal) {
	t.Helper()
	for _, p := range proposals {
		if p.Kind != learning.KindRemove {
			continue
		}
		if slices.Sort(p.DependsOn); !slices.Equal(p.DependsOn, []string{boss, caller}) {
			t.Errorf("the removal of %v lists %v", p.Agents, p.DependsOn)
		}
	}
}

// @obligation AC-65
// TestTheFleetReviewGivesTheTopFive reviews a fleet with candidates to improve, create, remove, merge and split, a
// contradiction and a duplicate, more than five in all, and gets exactly the five of the most expected gain from one
// read of the weekly rows and one of the open lessons.
func TestTheFleetReviewGivesTheTopFive(t *testing.T) {
	rows, open := weeklyRows(), openLessons()
	review, err := reviewOf(0, rows, open)
	if err != nil || len(review.Top) != learning.DefaultFleetTop || !review.Partial {
		t.Fatalf("the review gave %d proposals (partial %v), %v", len(review.Top), review.Partial, err)
	}
	if rows.calls != 1 || open.calls != 1 {
		t.Errorf("the review read the rows %d times and the lessons %d times", rows.calls, open.calls)
	}
	if first := review.Top[0]; first.Kind != learning.KindImprove || first.Agents[0] != slowAgent || first.Gain != 110 {
		t.Errorf("the best proposal was %+v", first)
	}
	if !slices.IsSortedFunc(review.Top, func(a, b fleet.Proposal) int { return cmp.Compare(b.Gain, a.Gain) }) {
		t.Errorf("the proposals are not ranked by gain: %+v", review.Top)
	}
}

// @obligation AC-65
// TestEveryKindOfProposalIsOffered finds each kind of proposal, a removal listing who depends on it.
func TestEveryKindOfProposalIsOffered(t *testing.T) {
	every, err := reviewOf(50, weeklyRows(), openLessons())
	if err != nil {
		t.Fatal(err)
	}
	kinds := []learning.Kind{}
	for _, p := range every.Top {
		kinds = append(kinds, p.Kind)
	}
	for _, want := range []learning.Kind{
		learning.KindImprove, learning.KindCreate, learning.KindRemove,
		learning.KindMergeSplit, learning.KindContradiction, learning.KindDuplicate,
	} {
		if !slices.Contains(kinds, want) {
			t.Errorf("no %s proposal in %v", want, kinds)
		}
	}
	expectRemovalDependents(t, every.Top)
}

// @obligation AC-65
// TestAReviewNamesWhatItCouldNotRead returns the failure of each source.
func TestAReviewNamesWhatItCouldNotRead(t *testing.T) {
	broken := errors.New("broken")
	for name, r := range map[string]fleet.Reviewer{
		"numbers":  {Numbers: &numbers{err: broken}, Open: &opens{}, Profiles: profiles{}},
		"lessons":  {Numbers: &numbers{}, Open: &opens{err: broken}, Profiles: profiles{}},
		"profiles": {Numbers: &numbers{}, Open: &opens{}, Profiles: profiles{err: broken}},
	} {
		if _, err := r.Run(context.Background(), tenant, "w"); !errors.Is(err, broken) {
			t.Errorf("%s failing gave %v", name, err)
		}
	}
	empty, err := fleet.Reviewer{Numbers: &numbers{}, Open: &opens{}, Profiles: profiles{}}.Run(
		context.Background(), tenant, "w")
	if err != nil || len(empty.Top) != 0 {
		t.Errorf("an empty fleet gave %+v, %v", empty, err)
	}
}
