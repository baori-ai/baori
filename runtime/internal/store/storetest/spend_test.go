package storetest

import (
	"errors"
	"runtime"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

type stopped struct {
	failed bool
}

func (*stopped) Helper() {}

func (s *stopped) Fatal(...any) {
	s.failed = true
	runtime.Goexit()
}

func (s *stopped) Fatalf(string, ...any) {
	s.Fatal()
}

func failsWith(check func(T)) bool {
	s := &stopped{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		check(s)
	}()
	<-done
	return s.failed
}

var errBroken = errors.New("broken")

type broken struct {
	store.Spend
	reserve, append, month bool
}

func (b broken) Reserve(e store.SpendEntry, fits func(store.MonthTotal) bool) (store.MonthTotal, bool, error) {
	if b.reserve {
		return store.MonthTotal{}, false, errBroken
	}
	return b.Spend.Reserve(e, fits)
}

func (b broken) Append(e store.SpendEntry) error {
	if b.append {
		return errBroken
	}
	return b.Spend.Append(e)
}

func (b broken) Month(agent, month string) (store.MonthTotal, error) {
	if b.month {
		return store.MonthTotal{}, errBroken
	}
	return b.Spend.Month(agent, month)
}

func TestTheMonthSpendChecksFailAStoreThatBreaksOrMiscounts(t *testing.T) {
	for name, check := range map[string]func(T){
		"race, reserve":   func(t T) { MonthSpendRace(t, broken{Spend: spend.NewMemory(), reserve: true}) },
		"race, month":     func(t T) { MonthSpendRace(t, broken{Spend: spend.NewMemory(), month: true}) },
		"settle, reserve": func(t T) { MonthSpendSettlesOnce(t, broken{Spend: spend.NewMemory(), reserve: true}) },
		"settle, append":  func(t T) { MonthSpendSettlesOnce(t, broken{Spend: spend.NewMemory(), append: true}) },
		"settle, file":    func(t T) { MonthSpendSettlesOnce(t, spend.NewMemory()) },
	} {
		if !failsWith(check) {
			t.Errorf("the %s check passed a store that should fail it", name)
		}
	}
}
