package conformance

import (
	"errors"
	"fmt"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// rounds is how many times each race runs, every round on a fresh key behind a shared barrier.
const rounds = 100

func races(t suite.T, h Harness) {
	t.Helper()
	t.Run("8 AC-2 of two answers on one approval exactly one wins and the other is already answered", func(t suite.T) {
		answersRace(t, fresh(t, h))
	})
	t.Run("9 AC-2 of two claims on one unique key exactly one wins", func(t suite.T) { claimsRace(t, fresh(t, h)) })
	t.Run("10 AC-2 of two runs created under one id exactly one wins", func(t suite.T) {
		createRace(t, fresh(t, h))
	})
}

// race starts two writers behind one barrier and gives what each returned.
func race(write func(who int) error) [2]error {
	var results [2]error
	var started, done sync.WaitGroup
	barrier := make(chan struct{})
	for who := range 2 {
		started.Add(1)
		done.Go(func() {
			started.Done()
			<-barrier
			results[who] = write(who)
		})
	}
	started.Wait()
	close(barrier)
	done.Wait()
	return results
}

func oneWon(t suite.T, round int, results [2]error, lost error) {
	t.Helper()
	won := 0
	for _, err := range results {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, lost):
			t.Fatalf("round %d: the losing writer got %v, want %v", round, err, lost)
		}
	}
	if won != 1 {
		t.Fatalf("round %d: %d writers won, want exactly one (%v)", round, won, results)
	}
}

func answersRace(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	for round := range rounds {
		id := fmt.Sprintf("ap_%d", round)
		must(t, s.CreateApproval(approvalOf(id, "r1")))
		results := race(func(who int) error {
			_, err := s.AnswerApproval(id, answerOf(fmt.Sprintf("person-%d", who)))
			return err
		})
		oneWon(t, round, results, store.ErrAlreadyAnswered)
	}
}

var errNotClaimed = errors.New("the key went to the other writer")

func claimsRace(t suite.T, s store.Store) {
	t.Helper()
	for round := range rounds {
		key := []string{fmt.Sprintf("order-%d", round)}
		results := race(func(who int) error {
			won, err := s.ClaimUnique(agentName, key, fmt.Sprintf("op_%d_%d", round, who))
			if err != nil || won {
				return err
			}
			return errNotClaimed
		})
		oneWon(t, round, results, errNotClaimed)
	}
}

func createRace(t suite.T, s store.Store) {
	t.Helper()
	for round := range rounds {
		id := fmt.Sprintf("run_%d", round)
		results := race(func(int) error { return s.CreateRun(runOf(id, noon())) })
		oneWon(t, round, results, store.ErrExists)
	}
}
