package claims_test

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/claims"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func TestAC121ClaimsConformanceRunsOnOneHandle(t *testing.T) {
	claims.Run(t, claims.Harness{Fresh: func(*testing.T) store.Store { return memory.New() }})
}

type greedy struct{ *memory.Store }

func (greedy) TakeLease(lease store.Lease, _ time.Time) (store.Lease, bool, error) {
	return lease, true, nil
}

func (greedy) FreeLease(string, string, string) (bool, error) { return true, nil }

func (greedy) HeldLease(scope, key string, now time.Time) (store.Lease, bool, error) {
	return store.Lease{Scope: scope, Key: key, Holder: "x", Until: now.Add(time.Hour)}, true, nil
}

func (greedy) SaveTicketAnswer(answer store.TicketAnswer) (store.TicketAnswer, bool, error) {
	return answer, true, nil
}

func (greedy) TicketAnswers(string) ([]store.TicketAnswer, error) { return nil, nil }

type failing struct{ *memory.Store }

var errBroken = errors.New("broken")

func (failing) TakeLease(store.Lease, time.Time) (store.Lease, bool, error) {
	return store.Lease{}, false, errBroken
}

func (failing) SaveTicketAnswer(store.TicketAnswer) (store.TicketAnswer, bool, error) {
	return store.TicketAnswer{}, false, errBroken
}

type stingy struct {
	*memory.Store
	first *store.Lease
}

func (s stingy) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	if s.first.Holder == "" {
		*s.first = lease
		return s.Store.TakeLease(lease, now)
	}
	return *s.first, false, nil
}

type refusing struct{ *memory.Store }

func (refusing) TakeLease(store.Lease, time.Time) (store.Lease, bool, error) {
	return store.Lease{}, false, nil
}

type seer struct{ *memory.Store }

func (s seer) HeldLease(scope, key string, now time.Time) (store.Lease, bool, error) {
	if key == "other" {
		return store.Lease{Holder: "ghost"}, true, nil
	}
	return s.Store.HeldLease(scope, key, now)
}

type forgetful struct{ *memory.Store }

func (forgetful) FreeLease(string, string, string) (bool, error) { return false, nil }

func (f forgetful) SaveTicketAnswer(answer store.TicketAnswer) (store.TicketAnswer, bool, error) {
	if answer.Attempt > 1 {
		return answer, false, nil
	}
	return f.Store.SaveTicketAnswer(answer)
}

func (f forgetful) TicketAnswers(string) ([]store.TicketAnswer, error) {
	return f.Store.TicketAnswers("run_1")
}

func TestTheClaimsSuiteNamesAStoreThatBreaksItsRules(t *testing.T) {
	for name, made := range map[string]func() store.Store{
		"greedy":    func() store.Store { return greedy{memory.New()} },
		"failing":   func() store.Store { return failing{memory.New()} },
		"stingy":    func() store.Store { return stingy{memory.New(), &store.Lease{}} },
		"forgetful": func() store.Store { return forgetful{memory.New()} },
	} {
		found := suite.Record(t, func(r suite.T) {
			claims.On(r, claims.Harness{
				Fresh:  func(*testing.T) store.Store { return made() },
				Second: func(_ *testing.T, s store.Store) store.Store { return s },
			})
		})
		if len(found) == 0 {
			t.Errorf("the %s store broke too few rules: %v", name, found)
		}
	}
}
