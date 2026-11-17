package spend_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

func TestTD01M7CQJ7BMHNAc18SecondGuardDoesNotDoubleCountSpend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	first := open(t, path, &bytes.Buffer{})
	if _, ok, err := first.Reserve(entry("", "r1/type/1", cents(0.5)), always); !ok || err != nil {
		t.Fatalf("reserve %v %v", ok, err)
	}
	second := open(t, path, &bytes.Buffer{})
	data, _ := os.ReadFile(filepath.Clean(path))
	if bytes.Contains(data, []byte(`"kind":"settle"`)) {
		t.Fatalf("a second guard settled the first guard's live reservation: %s", data)
	}
	if err := first.Append(entry(store.SpendSettle, "r1/type/1", cents(0.2))); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := second.Reserve(entry("", "r1/type/2", cents(0.1)), always); !ok || err != nil {
		t.Fatalf("reserve %v %v", ok, err)
	}
	if err := second.Append(entry(store.SpendRelease, "r1/type/2", nil)); err != nil {
		t.Fatal(err)
	}
	for name, book := range map[string]interface {
		Month(string, string) (store.MonthTotal, error)
	}{"first": first, "second": second} {
		total, err := book.Month(agent, nov)
		if err != nil || total.Cost == nil || total.Cost.Money.Amount < 0.19 || total.Cost.Money.Amount > 0.21 {
			t.Errorf("the %s guard counts %+v %v, want the one settle of 0.2", name, total.Cost, err)
		}
	}
}

func TestTD01M7CQJ7BMHNAc18ASettleOrReleaseForACallAlreadySettledIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	write(t, path,
		entry(store.SpendReserve, "r1/type/1", cents(0.5)),
		entry(store.SpendSettle, "r1/type/1", cents(0.5)),
		entry(store.SpendSettle, "r1/type/1", cents(0.2)),
		entry(store.SpendRelease, "r1/type/1", nil),
		entry(store.SpendSettle, "", cents(0.1)),
	)
	if got := amount(t, open(t, path, &bytes.Buffer{}), agent, nov); got < 0.59 || got > 0.61 {
		t.Errorf("the month holds %v, want the first settle and the call-less one only", got)
	}
}

func TestTD01M7CQJ7BMHNAc18AGuardThatStoppedWithoutClosingLeavesItsReservationsToSettle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	stale, tampered := entry(store.SpendReserve, "a", cents(0.25)), entry(store.SpendReserve, "b", cents(0.25))
	stale.Owner, tampered.Owner = "gone", "../escape"
	write(t, path, stale, tampered)
	if err := os.MkdirAll(path+".owners", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path+".owners", "gone"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := amount(t, open(t, path, &bytes.Buffer{}), agent, nov); got != 0.5 {
		t.Errorf("the month holds %v, want both worst cases", got)
	}
	if _, err := os.Stat(filepath.Join(path+".owners", "gone")); !os.IsNotExist(err) {
		t.Errorf("the stopped guard's owner file stayed: %v", err)
	}
}

func TestTD01M7CQJ7BMHNAc18AGuardThatCannotNameItselfDoesNotOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	if err := os.WriteFile(path+".owners", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := spend.Open(path, today(), slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("a guard opened with no place to name itself")
	}
}
