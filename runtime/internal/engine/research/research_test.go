package research_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/research"
)

const (
	slowOne = "slow one"
	soFar   = "so far"
)

type told struct {
	mu     sync.Mutex
	rounds []research.Round
}

func (t *told) add(r research.Round) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rounds = append(t.rounds, r)
}

func outcomes(t *told) []string {
	var got []string
	for _, r := range t.rounds {
		got = append(got, r.Outcome)
	}
	return got
}

// TestAC23AJoinAskingOneMoreRoundGetsEveryAnswerAndGapAndASecondRoundRuns is AC-23 at the driver: split gives
// branches, a late branch leaves a named gap, the join sees every answer and gap, asks again, and answers in round 2.
func TestAC23AJoinAskingOneMoreRoundGetsEveryAnswerAndGapAndASecondRoundRuns(t *testing.T) {
	var log told
	var seen [][]research.Answer
	var seenGaps [][]research.Gap
	r := research.Research{
		Rounds: 3, Branches: 10, Within: 50 * time.Millisecond, Lanes: 4,
		Split: func(_ context.Context, round int, previous any) ([]string, error) {
			if round == 1 {
				return []string{"who makes it?", "who sells it?", slowOne}, nil
			}
			return []string{fmt.Sprintf("follow up on %v", previous)}, nil
		},
		Branch: func(ctx context.Context, _ int, _ string, q string) (any, error) {
			if q == slowOne {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return strings.ToUpper(q), nil
		},
		Join: func(_ context.Context, round int, answers []research.Answer, gaps []research.Gap) (research.Joined, error) {
			seen = append(seen, answers)
			seenGaps = append(seenGaps, gaps)
			return research.Joined{Again: round == 1, Answer: fmt.Sprintf("draft %d", round)}, nil
		},
		Told: log.add,
	}
	got, err := research.Run(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answer != "draft 2" || got.Rounds != 2 || len(got.Gaps) != 0 {
		t.Fatalf("result = %+v", got)
	}
	joinSawEverything(t, seen, seenGaps)
	first, ended := log.rounds[0], []string{research.Again, research.Answered}
	if !reflect.DeepEqual(outcomes(&log), ended) || first.Branches != 3 || first.Answered != 2 {
		t.Fatalf("rounds = %+v", log.rounds)
	}
}

// joinSawEverything checks the join got every answer and the late branch's gap in round 1, and its own answer in 2.
func joinSawEverything(t *testing.T, seen [][]research.Answer, seenGaps [][]research.Gap) {
	t.Helper()
	if len(seen[0]) != 2 || seen[0][0].Question != "who makes it?" || seen[0][1].Answer != "WHO SELLS IT?" {
		t.Fatalf("round 1 answers = %+v", seen[0])
	}
	want := []research.Gap{{Question: slowOne, Reason: "late: past its deadline of 50ms"}}
	if !reflect.DeepEqual(seenGaps[0], want) {
		t.Fatalf("round 1 gaps = %+v", seenGaps[0])
	}
	if seen[1][0].Question != "follow up on draft 1" {
		t.Fatalf("round 2 split did not see the join's answer: %+v", seen[1])
	}
}

func TestAC23AFailedBranchLeavesAGapWithItsSentence(t *testing.T) {
	got, err := research.Run(context.Background(), research.Research{
		Split:  func(context.Context, int, any) ([]string, error) { return []string{"a"}, nil },
		Branch: func(context.Context, int, string, string) (any, error) { return nil, errors.New("the tool said no") },
		Join: func(_ context.Context, _ int, _ []research.Answer, gaps []research.Gap) (research.Joined, error) {
			return research.Joined{Answer: len(gaps)}, nil
		},
	})
	if err != nil || got.Answer != 1 || got.Gaps[0].Reason != "failed: the tool said no" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func joinAgain(context.Context, int, []research.Answer, []research.Gap) (research.Joined, error) {
	return research.Joined{Again: true, Answer: soFar}, nil
}

func answerAll(_ context.Context, _ int, _ string, q string) (any, error) { return q, nil }

func TestAC23TheRoundsCapEndsResearchWithTheAnswerSoFar(t *testing.T) {
	var log told
	got, err := research.Run(context.Background(), research.Research{
		Rounds: 2, Branches: 10,
		Split:  func(context.Context, int, any) ([]string, error) { return []string{"q"}, nil },
		Branch: answerAll, Join: joinAgain, Told: log.add,
	})
	if err != nil || got.Rounds != 2 || got.Answer != soFar {
		t.Fatalf("got %+v, %v", got, err)
	}
	if !reflect.DeepEqual(outcomes(&log), []string{research.Again, research.RoundsCap}) {
		t.Fatalf("rounds = %+v", log.rounds)
	}
}

func TestAC23TheBranchesCapLeavesNamedGapsAndEndsTheRounds(t *testing.T) {
	var log told
	got, err := research.Run(context.Background(), research.Research{
		Rounds: 5, Branches: 2,
		Split:  func(context.Context, int, any) ([]string, error) { return []string{"a", "b", "c"}, nil },
		Branch: answerAll, Join: joinAgain, Told: log.add,
	})
	if err != nil || got.Rounds != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	want := []research.Gap{{Question: "c", Reason: "the branches cap of 2 was reached"}}
	if !reflect.DeepEqual(got.Gaps, want) {
		t.Fatalf("gaps = %+v", got.Gaps)
	}
	if !reflect.DeepEqual(outcomes(&log), []string{research.BranchesCap}) {
		t.Fatalf("rounds = %+v", log.rounds)
	}
}

func TestAC23ASpentBudgetCapsTheRounds(t *testing.T) {
	var log told
	got, err := research.Run(context.Background(), research.Research{
		Rounds: 5, Branches: 10,
		Split:  func(context.Context, int, any) ([]string, error) { return []string{"q"}, nil },
		Branch: answerAll, Join: joinAgain, Told: log.add,
		Spent: func() bool { return len(outcomes(&log)) > 0 },
	})
	if err != nil || got.Rounds != 1 || got.Answer != soFar {
		t.Fatalf("got %+v, %v", got, err)
	}
	ended := []string{research.Again, research.Budget}
	if got.Gaps[0].Reason != "the budget was spent before round 2" || !reflect.DeepEqual(outcomes(&log), ended) {
		t.Fatalf("got %+v, rounds %+v", got, log.rounds)
	}
	if log.rounds[1].Gaps == nil || log.rounds[0].Gaps == nil {
		t.Fatal("a round's gaps are a list, never null")
	}
}

func TestASplitOrJoinThatFailsFailsTheStep(t *testing.T) {
	boom := errors.New("boom")
	_, err := research.Run(context.Background(), research.Research{
		Split: func(context.Context, int, any) ([]string, error) { return nil, boom },
	})
	if !errors.Is(err, boom) {
		t.Fatalf("split err = %v", err)
	}
	_, err = research.Run(context.Background(), research.Research{
		Split:  func(context.Context, int, any) ([]string, error) { return nil, nil },
		Branch: answerAll,
		Join: func(context.Context, int, []research.Answer, []research.Gap) (research.Joined, error) {
			return research.Joined{}, boom
		},
	})
	if !errors.Is(err, boom) {
		t.Fatalf("join err = %v", err)
	}
}

func TestAC16ABudgetSpentMidRoundStartsNoNewBranch(t *testing.T) {
	var mu sync.Mutex
	var started []string
	got, err := research.Run(context.Background(), research.Research{
		Rounds: 1, Branches: 10, Lanes: 1,
		Split: func(context.Context, int, any) ([]string, error) { return []string{"a", "b", "c"}, nil },
		Branch: func(_ context.Context, _ int, _ string, q string) (any, error) {
			mu.Lock()
			defer mu.Unlock()
			started = append(started, q)
			return q, nil
		},
		Join: joinAgain,
		Spent: func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(started) > 0
		},
	})
	if err != nil || !reflect.DeepEqual(started, []string{"a"}) {
		t.Fatalf("branches %v started after the cap: %v", started, err)
	}
	if len(got.Gaps) != 2 || got.Gaps[0].Question != "b" || got.Gaps[1].Question != "c" ||
		got.Gaps[0].Reason != "the budget was spent before this branch started" {
		t.Fatalf("the gaps are %+v", got.Gaps)
	}
}
