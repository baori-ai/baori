// Package research drives research in rounds of fan-out and join (B16): the split turns the question into small
// questions, each small question is a branch run in lanes through the loop driver under its own deadline, and the join
// takes every answer and every gap and gives the answer or asks another round. A branch that fails or passes its
// deadline leaves a named gap, never a failed run. The rounds cap, the branches cap or a spent budget ends it with the
// answer so far and its gaps; a budget spent mid-round starts no further branch. The package runs no step itself:
// the engine gives it the three.
package research

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
)

// How a round ended, as the research.round event says it.
const (
	Answered    = "answered"
	Again       = "again"
	RoundsCap   = "rounds_cap"
	BranchesCap = "branches_cap"
	Budget      = "budget"
)

// Gap is a small question that got no answer, and why.
type Gap struct {
	Question string `json:"question"`
	Reason   string `json:"reason"`
}

// Answer is a small question's answer.
type Answer struct {
	Question string `json:"question"`
	Answer   any    `json:"answer"`
}

// Joined is what the join gave: another round, or the answer. A join asking another round may give its answer so far.
type Joined struct {
	Again  bool
	Answer any
}

// Round is one round as the research.round event records it.
type Round struct {
	Number   int
	Branches int
	Answered int
	Gaps     []Gap
	Outcome  string
}

// Result is the research step's output: the answer, the gaps of the last round and how many rounds ran.
type Result struct {
	Answer any   `json:"answer"`
	Gaps   []Gap `json:"gaps"`
	Rounds int   `json:"rounds"`
}

// Research is one research step to drive.
type Research struct {
	// Rounds and Branches are the caps: the most rounds, and the most branches over every round. Below one counts as one.
	Rounds   int
	Branches int
	// Within is each branch's deadline; zero has none.
	Within time.Duration
	// Lanes is how many branches run at once; below one counts as one.
	Lanes int
	// Split gives the round's small questions, with the join's last answer (nil in the first round).
	Split func(ctx context.Context, round int, previous any) ([]string, error)
	// Branch answers one small question; an error leaves a gap with its sentence.
	Branch func(ctx context.Context, round int, key, question string) (any, error)
	// Join takes the round's answers and gaps.
	Join func(ctx context.Context, round int, answers []Answer, gaps []Gap) (Joined, error)
	// Spent says the run's budget is spent; nil never is.
	Spent func() bool
	// Told is told each round as it ends; nil is quiet.
	Told func(Round)
}

// Run drives the rounds to the answer or to a cap. An error is a split or a join that failed: the step fails.
func Run(ctx context.Context, r Research) (Result, error) {
	left := max(r.Branches, 1)
	var out Result
	for round := 1; ; round++ {
		if r.Spent != nil && r.Spent() {
			gap := Gap{Reason: "the budget was spent before round " + strconv.Itoa(round)}
			out.Gaps = append(out.Gaps, gap)
			r.tell(Round{Number: round, Gaps: []Gap{gap}, Outcome: Budget})
			return out, nil
		}
		questions, err := r.Split(ctx, round, out.Answer)
		if err != nil {
			return out, err
		}
		run, capped := questions, []Gap(nil)
		if len(run) > left {
			run = questions[:left]
			reason := fmt.Sprintf("the branches cap of %d was reached", max(r.Branches, 1))
			for _, q := range questions[left:] {
				capped = append(capped, Gap{Question: q, Reason: reason})
			}
		}
		left -= len(run)
		answers, gaps := r.branches(ctx, round, run)
		gaps = append(gaps, capped...)
		joined, err := r.Join(ctx, round, answers, gaps)
		if err != nil {
			return out, err
		}
		out = Result{Answer: joined.Answer, Gaps: gaps, Rounds: round}
		outcome := r.outcome(joined, round, left)
		r.tell(Round{Number: round, Branches: len(run), Answered: len(answers), Gaps: gaps, Outcome: outcome})
		if outcome != Again {
			return out, nil
		}
	}
}

func (r Research) outcome(joined Joined, round, left int) string {
	switch {
	case !joined.Again:
		return Answered
	case round >= max(r.Rounds, 1):
		return RoundsCap
	case left <= 0:
		return BranchesCap
	}
	return Again
}

func (r Research) tell(round Round) {
	if round.Gaps == nil {
		round.Gaps = []Gap{}
	}
	if r.Told != nil {
		r.Told(round)
	}
}

// settled is one branch's answer, or the gap it left.
type settled struct {
	answer any
	gap    *Gap
}

// branches runs the round's small questions in lanes through the loop driver, each under its deadline, and gives the
// answers and gaps in question order.
func (r Research) branches(ctx context.Context, round int, questions []string) ([]Answer, []Gap) {
	list := make([]any, len(questions))
	for i, q := range questions {
		list[i] = q
	}
	items, _ := loop.NewList(list, "", max(len(list), 1))
	body := func(ctx context.Context, item loop.Item, _ any) (any, bool) {
		return r.branch(ctx, round, item.Key, item.Value.(string)), true
	}
	ran := loop.Run(ctx, loop.Loop{Items: items, Body: body, Lanes: max(r.Lanes, 1)})
	answers, gaps := []Answer{}, []Gap{}
	for i, result := range ran.Results {
		got := result.Value.(settled)
		if got.gap != nil {
			gaps = append(gaps, *got.gap)
			continue
		}
		answers = append(answers, Answer{Question: questions[i], Answer: got.answer})
	}
	return answers, gaps
}

// branch runs one branch under its deadline: an error or a passed deadline is a gap naming the question. A spent
// budget starts no branch: its question is a gap.
func (r Research) branch(ctx context.Context, round int, key, question string) settled {
	if r.Spent != nil && r.Spent() {
		return settled{gap: &Gap{Question: question, Reason: "the budget was spent before this branch started"}}
	}
	if r.Within > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.Within)
		defer cancel()
	}
	type done struct {
		answer any
		err    error
	}
	ready := make(chan done, 1)
	go func() {
		answer, err := r.Branch(ctx, round, key, question)
		ready <- done{answer, err}
	}()
	select {
	case got := <-ready:
		if got.err != nil {
			return settled{gap: &Gap{Question: question, Reason: "failed: " + got.err.Error()}}
		}
		return settled{answer: got.answer}
	case <-ctx.Done():
		<-ready
		return settled{gap: &Gap{Question: question, Reason: "late: past its deadline of " + r.Within.String()}}
	}
}
