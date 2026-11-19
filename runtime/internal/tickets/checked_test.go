package tickets_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// keeper keeps the first answer of each step attempt, as the run database does, and counts what reaches it.
type keeper struct {
	mu      sync.Mutex
	first   map[tickets.Ref]any
	reached atomic.Int64
	applied atomic.Int64
}

func (k *keeper) AnswerTicket(ref tickets.Ref, payload any) (bool, error) {
	k.reached.Add(1)
	k.mu.Lock()
	defer k.mu.Unlock()
	if kept, found := k.first[ref]; found {
		if kept != payload {
			return false, tickets.ErrAnswered
		}
		return false, nil
	}
	k.first[ref] = payload
	k.applied.Add(1)
	return true, nil
}

func checkedOn(desk frontdesk.Desk) (tickets.Checked, *keeper) {
	host := &keeper{first: map[tickets.Ref]any{}}
	return tickets.Checked{Host: host, Desk: desk, Tenant: "t1", Now: time.Now}, host
}

// AC-16: many senders of the same answer at once apply it exactly once.
func TestAC16ManySendersOfOneAnswerApplyItOnce(t *testing.T) {
	checked, host := checkedOn(frontdesk.NewInside(time.Now))
	var firsts atomic.Int64
	var done sync.WaitGroup
	for range 16 {
		done.Add(1)
		go func() {
			defer done.Done()
			if first, err := checked.AnswerTicket(ref(), "yes"); first && err == nil {
				firsts.Add(1)
			}
		}()
	}
	done.Wait()
	if firsts.Load() != 1 || host.applied.Load() != 1 {
		t.Fatalf("%d senders were first and %d answers applied, want one each", firsts.Load(), host.applied.Load())
	}
}

// AC-19 FR-19: the same answer again gets the outcome of the first from the ticket check, without reaching the run
// database; AC-20: a different answer is refused as already answered.
func TestAC19AC20ARepeatIsAnsweredFromTheTicketCheckAndADifferentAnswerLoses(t *testing.T) {
	checked, host := checkedOn(frontdesk.NewInside(time.Now))
	if first, err := checked.AnswerTicket(ref(), "yes"); !first || err != nil {
		t.Fatalf("the first answer gave %v %v", first, err)
	}
	if first, err := checked.AnswerTicket(ref(), "yes"); first || err != nil {
		t.Fatalf("the same answer again gave %v %v, want already received", first, err)
	}
	if _, err := checked.AnswerTicket(ref(), "no"); !errors.Is(err, tickets.ErrAnswered) {
		t.Fatalf("a different answer gave %v, want already answered", err)
	}
	if host.reached.Load() != 1 {
		t.Fatalf("the run database was reached %d times, want once", host.reached.Load())
	}
	if _, verdictErr := checked.TicketVerdict(); verdictErr != nil {
		t.Fatal(verdictErr)
	}
}

// FR-19: a lost ticket check costs one read of the run database and never a second apply.
func TestFR19ALostTicketCheckCostsOneReadAndNeverASecondApply(t *testing.T) {
	desk := frontdesk.NewInside(time.Now)
	checked, host := checkedOn(desk)
	_, _ = checked.AnswerTicket(ref(), "yes")
	parked := stepplan.ParkedID(ref().RunID, ref().Path, ref().Attempt)
	key := frontdesk.Key{Tenant: "t1", Kind: frontdesk.TicketCheck, Name: parked}
	if err := desk.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if first, err := checked.AnswerTicket(ref(), "yes"); first || err != nil || host.applied.Load() != 1 {
		t.Fatalf("a repeat after the check was lost gave %v %v with %d applied", first, err, host.applied.Load())
	}
}

// broken is a front desk that cannot be reached.
type broken struct{ frontdesk.Desk }

func (broken) Get(context.Context, frontdesk.Key) (frontdesk.Item, bool, error) {
	return frontdesk.Item{}, false, frontdesk.ErrUnreachable
}

// AC-12: with the front desk unreachable, a ticket answer is told to retry later and nothing reaches the run.
func TestAC12ATicketAnswerOnAnUnreachableDeskIsToldToRetryLater(t *testing.T) {
	checked, host := checkedOn(broken{})
	_, err := checked.AnswerTicket(ref(), "yes")
	if !errors.Is(err, tickets.ErrRetryLater) || host.reached.Load() != 0 {
		t.Fatalf("an unreachable desk gave %v with the run reached %d times", err, host.reached.Load())
	}
}

// AC-13: a replay of the same answer after its de-duplication entry expired is applied at most once: first answer
// wins on the parked step id in the run database.
func TestAC13AReplayAfterTheDeDuplicationEntryExpiredIsAppliedAtMostOnce(t *testing.T) {
	now := time.Now()
	clock := func() time.Time { return now }
	host := &keeper{first: map[tickets.Ref]any{}}
	checked := tickets.Checked{Host: host, Desk: frontdesk.NewInside(clock), Tenant: "t1", Now: clock}
	if first, err := checked.AnswerTicket(ref(), "yes"); !first || err != nil {
		t.Fatalf("the first delivery gave %v %v", first, err)
	}
	now = now.Add(tickets.CheckKept + time.Minute)
	if first, err := checked.AnswerTicket(ref(), "yes"); first || err != nil || host.applied.Load() != 1 {
		t.Fatalf("the replay gave %v %v with %d applied, want already received and one apply", first, err,
			host.applied.Load())
	}
	if host.reached.Load() != 2 {
		t.Errorf("the replay reached the run database %d times in all, want it read once more", host.reached.Load())
	}
}
