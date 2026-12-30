package folderwire_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/folderwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func opened(t *testing.T) *embedded.Store {
	t.Helper()
	held, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	return held
}

func onLambda(name string) string {
	return map[string]string{keyedwire.FunctionNameKey: "baori-guard"}[name]
}

func asks(signer string, days int) gateevent.Event {
	event := gateevent.New(gateevent.SetFolders, signer, "sara", time.Unix(1000, 0))
	event.Days = days
	return event
}

// @obligation AC-99
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC99OnlyAPersonLowersTheDaysAndALongerPlanStaysInForce(t *testing.T) {
	held, plans := opened(t), t.TempDir()
	for name, text := range map[string]string{"a.json": `{"runFolderDays":25}`, "b.json": `{"runFolderDays":15}`} {
		if err := os.WriteFile(filepath.Join(plans, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(plans, "c.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	least := folderwire.Least(onLambda, held)
	for _, one := range []struct {
		signer           string
		days, set, force int
		already          bool
	}{
		{gateevent.SignerEgret, 20, 20, 25, false},
		{gateevent.SignerEgret, 20, 20, 25, true},
		{gateevent.SignerEgret, 16, 20, 25, false},
		{gateevent.SignerPerson, 16, 16, 25, false},
		{gateevent.SignerPerson, 30, 30, 30, false},
	} {
		got, err := folderwire.Set(t.Context(), held, plans, asks(one.signer, one.days))
		if err != nil || got.Days != one.set || got.DaysInForce != one.force || got.Already != one.already {
			t.Errorf("AC-99 %+v answered %+v, %v", one, got, err)
		}
		if days, err := least(t.Context()); err != nil || days != one.set {
			t.Errorf("AC-99 the sweep keeps %d days, %v, want %d", days, err, one.set)
		}
	}
	_ = held.Close()
	if _, err := folderwire.Set(t.Context(), held, plans, asks(gateevent.SignerPerson, 20)); err == nil {
		t.Error("AC-99 a closed store took the days")
	}
}

func TestAC99AGuardOffLambdaOrWithNoSQLStoreHasNoDaysOfAGate(t *testing.T) {
	if folderwire.Least(func(string) string { return "" }, opened(t)) != nil ||
		folderwire.Least(onLambda, memory.New()) != nil {
		t.Error("AC-99 a guard no gate reaches has days of a gate")
	}
}

func TestAC99ADayTheTableDoesNotTakeIsNoAnswer(t *testing.T) {
	held := opened(t)
	if _, err := folderwire.Set(t.Context(), held, t.TempDir(), asks(gateevent.SignerPerson, 20)); err != nil {
		t.Fatal(err)
	}
	db, _, _ := held.TableParts()
	for _, on := range []string{"INSERT", "UPDATE"} {
		if _, err := db.ExecContext(t.Context(), `CREATE TRIGGER no_`+on+` BEFORE `+on+` ON `+tableName(t, held)+
			` BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := folderwire.Set(t.Context(), held, t.TempDir(), asks(gateevent.SignerPerson, 30)); err == nil {
		t.Error("AC-99 days that were not kept were answered")
	}
}

// tableName is the table the days are kept in, the one the first use made.
func tableName(t *testing.T, held *embedded.Store) string {
	t.Helper()
	db, _, _ := held.TableParts()
	var name string
	if err := db.QueryRowContext(t.Context(),
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE '%folder%'`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}
