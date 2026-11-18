package storetest

import (
	"fmt"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// T is what the month spend checks need of a test, so a check that fails can itself be tested.
type T interface {
	Helper()
	Fatal(args ...any)
	Fatalf(format string, args ...any)
}

// Racers is how many reservations the month spend race sends at once.
const Racers = 200

const (
	spendAgent = "refund"
	spendMonth = "2026-11"
	spendLimit = 50
)

func euros(amount float64) *events.Cost {
	return &events.Cost{Money: &plan.Money{Amount: amount, Currency: "EUR"}, TokensIn: 10}
}

// MonthSpendRace sends Racers reservations of one euro at once against a fresh month with a budget of fifty, and
// checks that exactly fifty are held and the month never passes its limit.
func MonthSpendRace(t T, spend store.Spend) {
	t.Helper()
	var wait sync.WaitGroup
	var mu sync.Mutex
	held, failures := 0, []error{}
	for i := range Racers {
		wait.Go(func() {
			e := store.SpendEntry{Agent: spendAgent, Month: spendMonth, Call: callID(i), Cost: euros(1), At: time.Now()}
			_, ok, err := spend.Reserve(e, func(total store.MonthTotal) bool {
				return total.Cost == nil || total.Cost.Money.Amount+1 <= spendLimit
			})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, err)
			}
			if ok {
				held++
			}
		})
	}
	wait.Wait()
	if len(failures) > 0 || held != spendLimit {
		t.Fatalf("%d reservations were held of a budget of %d (failures %v)", held, spendLimit, failures)
	}
	total, err := spend.Month(spendAgent, spendMonth)
	if err != nil || total.Cost.Money.Amount != spendLimit {
		t.Fatalf("the month holds %+v (%v), not the %d of the budget", total.Cost, err, spendLimit)
	}
}

// MonthSpendSettlesOnce settles and releases calls twice, one of them in the month after its reservation, and checks
// each counts once in the month it was reserved in.
func MonthSpendSettlesOnce(t T, spend store.Spend) {
	t.Helper()
	for _, call := range []string{"settled", "released"} {
		e := store.SpendEntry{Agent: spendAgent, Month: spendMonth, Call: call, Cost: euros(5), At: time.Now()}
		if _, ok, err := spend.Reserve(e, func(store.MonthTotal) bool { return true }); !ok || err != nil {
			t.Fatalf("reserving %s: %v", call, err)
		}
	}
	later := "2026-12"
	for range 2 {
		for _, e := range []store.SpendEntry{
			{Kind: store.SpendSettle, Agent: spendAgent, Month: later, Call: "settled", Cost: euros(3)},
			{Kind: store.SpendRelease, Agent: spendAgent, Month: spendMonth, Call: "released"},
		} {
			if err := spend.Append(e); err != nil {
				t.Fatal(err)
			}
		}
	}
	monthHolds(t, spend, spendMonth, euros(3))
	monthHolds(t, spend, later, nil)
}

func monthHolds(t T, spend store.Spend, month string, want *events.Cost) {
	t.Helper()
	total, err := spend.Month(spendAgent, month)
	same := total.Cost == nil && want == nil || total.Cost != nil && want != nil &&
		total.Cost.Money.Amount == want.Money.Amount && total.Cost.TokensIn == want.TokensIn
	if err != nil || !same {
		t.Fatalf("%s holds %+v (%v), want %+v", month, total.Cost, err, want)
	}
}

func callID(i int) string {
	return fmt.Sprintf("call-%03d", i)
}
