package storetest

import (
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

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
func MonthSpendRace(t *testing.T, spend store.Spend) {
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
func MonthSpendSettlesOnce(t *testing.T, spend store.Spend) {
	t.Helper()
	always := func(store.MonthTotal) bool { return true }
	for _, call := range []string{"settled", "released"} {
		e := store.SpendEntry{Agent: spendAgent, Month: spendMonth, Call: call, Cost: euros(5), At: time.Now()}
		if _, ok, err := spend.Reserve(e, always); !ok || err != nil {
			t.Fatalf("reserving %s: %v", call, err)
		}
	}
	later := "2026-12"
	for range 2 {
		settle := store.SpendEntry{Kind: store.SpendSettle, Agent: spendAgent, Month: later, Call: "settled", Cost: euros(3)}
		release := store.SpendEntry{Kind: store.SpendRelease, Agent: spendAgent, Month: spendMonth, Call: "released"}
		if err := spend.Append(settle); err != nil {
			t.Fatal(err)
		}
		if err := spend.Append(release); err != nil {
			t.Fatal(err)
		}
	}
	total, err := spend.Month(spendAgent, spendMonth)
	if err != nil || total.Cost == nil || total.Cost.Money.Amount != 3 || total.Cost.TokensIn != 10 {
		t.Fatalf("the reserved month holds %+v (%v), not the one settlement of 3", total.Cost, err)
	}
	if next, err := spend.Month(spendAgent, later); err != nil || next.Cost != nil {
		t.Fatalf("the settle month holds %+v (%v)", next.Cost, err)
	}
}

func callID(i int) string {
	return "call-" + string(rune('a'+i%26)) + string(rune('a'+i/26))
}
