package conformance

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// writerRounds is how many times the writers race, every round on a fresh key behind one barrier.
const writerRounds = 100

func oneWriterWins(t suite.T, d wire.Driver) {
	t.Helper()
	for round := range writerRounds {
		key := keyOf(tenantA, notes, fmt.Sprintf("d%d", round))
		first := raceWriters(t, d, key, 0)
		raceWriters(t, d, key, first)
	}
}

// raceWriters releases two writers on one expected version together and checks exactly one stored, the other got a
// conflict, and the record holds the winner's body. It gives the version the winner stored.
func raceWriters(t suite.T, d wire.Driver, key wire.Key, expected int) int {
	t.Helper()
	var results [2]wire.PutResult
	var errs [2]error
	var started, done sync.WaitGroup
	barrier := make(chan struct{})
	for who := range 2 {
		started.Add(1)
		done.Go(func() {
			started.Done()
			<-barrier
			results[who], errs[who] = d.PutIfVersion(context.Background(), wire.Put{
				Key: key, Expected: expected, Body: bodyOf(fmt.Sprintf("writer-%d", who)),
			})
		})
	}
	started.Wait()
	close(barrier)
	done.Wait()
	if err := errors.Join(errs[0], errs[1]); err != nil {
		t.Fatalf("%s from %d: a writer failed: %v", key.SubjectDigest, expected, err)
	}
	winner, won := winnerOf(results)
	if !won {
		t.Fatalf("%s from %d: want one stored and one conflict, got %+v", key.SubjectDigest, expected, results)
	}
	record, found, err := d.Get(context.Background(), key)
	if err != nil || !found || record.Version != results[winner].Version ||
		!reflect.DeepEqual(record.Body, bodyOf(fmt.Sprintf("writer-%d", winner))) {
		t.Fatalf("%s from %d: the record is %+v (found %v, err %v), want the body of writer %d", key.SubjectDigest,
			expected, record, found, err, winner)
	}
	return results[winner].Version
}

// winnerOf says which of two writers stored, when exactly one stored and the other got a conflict.
func winnerOf(results [2]wire.PutResult) (int, bool) {
	first, second := results[0].Outcome, results[1].Outcome
	switch {
	case first == wire.OutcomeStored && second == wire.OutcomeConflict:
		return 0, true
	case first == wire.OutcomeConflict && second == wire.OutcomeStored:
		return 1, true
	default:
		return 0, false
	}
}
