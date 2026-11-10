package spend_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

const (
	agent = "refund"
	nov   = "2026-11"
)

func today() time.Time { return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC) }

func cents(amount float64) *events.Cost {
	return &events.Cost{Money: &plan.Money{Amount: amount, Currency: "EUR"}, TokensIn: 1}
}

func entry(kind, call string, cost *events.Cost) store.SpendEntry {
	return store.SpendEntry{
		Kind: kind, Agent: agent, Month: nov, Run: "r1", Step: "type", Call: call, Cost: cost, At: today(),
	}
}

func always(store.MonthTotal) bool { return true }

func open(t *testing.T, path string, logs *bytes.Buffer) *spend.Book {
	t.Helper()
	book, err := spend.Open(path, today(), slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	return book
}

func amount(t *testing.T, book *spend.Book, agentName, month string) float64 {
	t.Helper()
	total, err := book.Month(agentName, month)
	if err != nil {
		t.Fatal(err)
	}
	if total.Cost == nil || total.Cost.Money == nil {
		return 0
	}
	return total.Cost.Money.Amount
}

// Proves AC-9.
func TestAC9AReservationLeftOpenByACrashedGuardSettlesAtItsWorstCaseOnStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	first := open(t, path, &bytes.Buffer{})
	if _, ok, err := first.Reserve(entry("", "r1/type/1", cents(0.3)), always); !ok || err != nil {
		t.Fatalf("reserve %v %v", ok, err)
	}
	_ = first.Close()
	second := open(t, path, &bytes.Buffer{})
	if got := amount(t, second, agent, nov); got != 0.3 {
		t.Fatalf("the month holds %v, want the worst case 0.3", got)
	}
	data, _ := os.ReadFile(filepath.Clean(path))
	if !strings.Contains(string(data), `"kind":"settle"`) || !strings.Contains(string(data), `"estimate":true`) {
		t.Fatalf("no estimate settlement was written: %s", data)
	}
	third := open(t, path, &bytes.Buffer{})
	if got := amount(t, third, agent, nov); got != 0.3 {
		t.Fatalf("a second start counted the reservation again: %v", got)
	}
}

// Proves AC-10.
func TestAC10MonthSpendSurvivesARestartAndANewMonthStartsFromZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	first := open(t, path, &bytes.Buffer{})
	_, _, _ = first.Reserve(entry("", "c1", cents(0.5)), always)
	if err := first.Append(entry(store.SpendSettle, "c1", cents(0.2))); err != nil {
		t.Fatal(err)
	}
	_ = first.Append(entry(store.SpendStep, "", nil))
	timed := entry(store.SpendTime, "", nil)
	timed.Millis = 1500
	_ = first.Append(timed)
	_ = first.Close()
	second := open(t, path, &bytes.Buffer{})
	total, _ := second.Month(agent, nov)
	if total.Cost.Money.Amount != 0.2 || total.Steps != 1 || total.Time != 1500*time.Millisecond {
		t.Fatalf("after a restart the month holds %+v %+v", total, total.Cost.Money)
	}
	if got := amount(t, second, agent, store.MonthOf(today().AddDate(0, 1, 0))); got != 0 {
		t.Fatalf("the next month starts at %v", got)
	}
}

// Proves AC-11.
func TestAC11ManyWritersAtOnceLoseAndDoubleNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	book := open(t, path, &bytes.Buffer{})
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			call := fmt.Sprintf("c%d", i)
			_, _, _ = book.Reserve(entry("", call, cents(0.02)), always)
			_ = book.Append(entry(store.SpendSettle, call, cents(0.01)))
		})
	}
	wg.Wait()
	_ = book.Close()
	reloaded := open(t, path, &bytes.Buffer{})
	if got := amount(t, reloaded, agent, nov); got != 0.5 {
		t.Fatalf("the month holds %v, want 0.5", got)
	}
}

// Proves AC-12.
func TestAC12ATornLastLineIsSkippedCutAndWarnedAbout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	first := open(t, path, &bytes.Buffer{})
	_ = first.Append(entry(store.SpendSettle, "c1", cents(0.1)))
	_ = first.Close()
	data, _ := os.ReadFile(filepath.Clean(path))
	torn := entry(store.SpendSettle, "c2", cents(0.1))
	write(t, path, entry(store.SpendSettle, "c1", cents(0.1)), torn)
	whole, _ := os.ReadFile(filepath.Clean(path))
	data = whole[:len(data)]
	if err := os.Truncate(path, int64(len(whole)-7)); err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	second := open(t, path, logs)
	if got := amount(t, second, agent, nov); got != 0.1 || !strings.Contains(logs.String(), "torn") {
		t.Fatalf("the month holds %v, logs %q", got, logs.String())
	}
	if cut, _ := os.ReadFile(filepath.Clean(path)); !bytes.Equal(cut, data) {
		t.Fatalf("the torn line was not cut: %q", cut)
	}
}

// Proves AC-13.
func TestAC13AnUnknownFormatVersionLeavesTheRecordUnreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	line := `{"format":2,"kind":"settle","agent":"refund","month":"2026-11","at":"2026-11-01T00:00:00Z"}` + "\n"
	if err := os.WriteFile(filepath.Clean(path), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	book := open(t, path, &bytes.Buffer{})
	if _, err := book.Month(agent, nov); !errors.Is(err, store.ErrSpendUnreadable) {
		t.Fatalf("an unknown version read as %v", err)
	}
	if _, _, err := book.Reserve(entry("", "c", cents(0.1)), always); !errors.Is(err, store.ErrSpendUnreadable) {
		t.Fatal("a reservation went into an unreadable record")
	}
	if err := book.Append(entry(store.SpendStep, "", nil)); !errors.Is(err, store.ErrSpendUnreadable) {
		t.Fatal("an entry went into an unreadable record")
	}
}

func TestABrokenLineBeforeTheLastLeavesTheRecordUnreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	if err := os.WriteFile(filepath.Clean(path), []byte("{nope\n{\"format\":1}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := open(t, path, &bytes.Buffer{}).Month(agent, nov); !errors.Is(err, store.ErrSpendUnreadable) {
		t.Fatalf("a broken line read as %v", err)
	}
}

// Proves AC-15.
func TestAC15OnlyThisAgentsCurrentMonthCounts(t *testing.T) {
	book := spend.NewMemory()
	_ = book.Append(entry(store.SpendSettle, "a", cents(0.1)))
	other := entry(store.SpendSettle, "b", cents(0.4))
	other.Agent = "other"
	_ = book.Append(other)
	earlier := entry(store.SpendSettle, "c", cents(0.8))
	earlier.Month = "2026-10"
	_ = book.Append(earlier)
	if got := amount(t, book, agent, nov); got != 0.1 {
		t.Fatalf("the month holds %v", got)
	}
}

func TestAReservationThatDoesNotFitIsNotRecorded(t *testing.T) {
	book := spend.NewMemory()
	total, ok, err := book.Reserve(entry("", "c", cents(1)), func(store.MonthTotal) bool { return false })
	if ok || err != nil || total.Cost != nil {
		t.Fatalf("ok %v err %v total %+v", ok, err, total)
	}
	_ = book.Append(entry(store.SpendRelease, "c", nil))
	if got := amount(t, book, agent, nov); got != 0 || book.Close() != nil {
		t.Fatalf("the month holds %v", got)
	}
}

func TestMonthsOlderThanTheLastTwelveArePrunedOnLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	old := entry(store.SpendSettle, "old", cents(1))
	old.Month, old.Format = "2025-11", store.SpendFormat
	kept := entry(store.SpendSettle, "kept", cents(1))
	kept.Month, kept.Format = "2025-12", store.SpendFormat
	book := spend.NewMemory()
	_ = book.Close()
	write(t, path, old, kept)
	reloaded := open(t, path, &bytes.Buffer{})
	data, _ := os.ReadFile(filepath.Clean(path))
	if strings.Contains(string(data), `"old"`) || amount(t, reloaded, agent, "2025-12") != 1 {
		t.Fatalf("the record after pruning: %s", data)
	}
}

func TestASpendRecordInAFolderThatCannotBeOpenedFailsToOpen(t *testing.T) {
	quiet := slog.New(slog.DiscardHandler)
	if _, err := spend.Open(filepath.Join(t.TempDir(), "none", "spend.jsonl"), today(), quiet); err == nil {
		t.Fatal("a record in a missing folder opened")
	}
	if _, err := spend.Open(t.TempDir(), today(), slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("a folder opened as a record")
	}
}

func TestAnEntryThatCannotBeWrittenIsAnErrorAndNotCounted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	book := open(t, path, &bytes.Buffer{})
	_ = book.Close()
	if err := book.Append(entry(store.SpendSettle, "c", cents(0.1))); err == nil || amount(t, book, agent, nov) != 0 {
		t.Fatal("a write to a closed record was counted")
	}
}
