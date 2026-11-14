package spend_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

func write(t *testing.T, path string, entries ...store.SpendEntry) {
	t.Helper()
	data := []byte{}
	for _, e := range entries {
		if e.Format == 0 {
			e.Format = store.SpendFormat
		}
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		data = append(append(data, line...), '\n')
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func underOne(total store.MonthTotal) bool {
	held := 0.0
	if total.Cost != nil && total.Cost.Money != nil {
		held = total.Cost.Money.Amount
	}
	return held+0.6 <= 1
}

func TestTD01M72PCRCWAc28TwoBooksOnOneFileCannotBothPassTheMonthTotal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	first, second := open(t, path, &bytes.Buffer{}), open(t, path, &bytes.Buffer{})
	if _, ok, err := first.Reserve(entry("", "a/1", cents(0.6)), underOne); !ok || err != nil {
		t.Fatalf("the first reservation gave %v and %v", ok, err)
	}
	if _, ok, err := second.Reserve(entry("", "b/1", cents(0.6)), underOne); ok || err != nil {
		t.Fatalf("the second book passed the month total of 1 with %v and %v", ok, err)
	}
	if got := amount(t, second, agent, nov); got != 0.6 {
		t.Errorf("the second book counts %v, want the first book's 0.6", got)
	}
}

func TestTD01M72PCRCWAc28TwoBooksRacingOneMonthTotalAdmitOne(t *testing.T) {
	for round := range 20 {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("spend-%d.jsonl", round))
		books := [2]*spend.Book{open(t, path, &bytes.Buffer{}), open(t, path, &bytes.Buffer{})}
		var passed atomic.Int64
		var group sync.WaitGroup
		for who, book := range books {
			group.Go(func() {
				if _, ok, err := book.Reserve(entry("", fmt.Sprintf("c/%d", who), cents(0.6)), underOne); ok && err == nil {
					passed.Add(1)
				}
			})
		}
		group.Wait()
		if passed.Load() != 1 {
			t.Fatalf("round %d: %d books passed the month total, want one", round, passed.Load())
		}
	}
}

func TestTD01M72PCRCWAc28AWriteThatFailsPartWayIsCutBackAndTheRecordStaysReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	book := open(t, path, &bytes.Buffer{})
	if err := book.Append(entry(store.SpendSettle, "a/1", cents(0.2))); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Clean(path))
	spend.FailWritesPartWay(book)
	if err := book.Append(entry(store.SpendSettle, "a/2", cents(0.5))); err == nil {
		t.Fatal("a write that failed part way was not an error")
	}
	after, _ := os.ReadFile(filepath.Clean(path))
	if !bytes.Equal(before, after) {
		t.Errorf("the record is %q, want it cut back to %q", after, before)
	}
	again := open(t, path, &bytes.Buffer{})
	if got := amount(t, again, agent, nov); got != 0.2 {
		t.Errorf("the record reads %v, want the good line's 0.2", got)
	}
}

func TestTD01M72PCRCWATornLineLeftByAnotherGuardIsCutBeforeTheNextDecision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	logs := &bytes.Buffer{}
	book := open(t, path, logs)
	write(t, path, entry(store.SpendSettle, "x/1", cents(0.1)))
	torn, _ := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = torn.WriteString(`{"kind":"set`)
	_ = torn.Close()
	if err := book.Append(entry(store.SpendSettle, "a/1", cents(0.2))); err != nil {
		t.Fatal(err)
	}
	if got := amount(t, book, agent, nov); got < 0.29 || got > 0.31 || !strings.Contains(logs.String(), "torn") {
		t.Errorf("the book counts %v with log %q, want 0.3 and the torn line cut", got, logs.String())
	}
	if got := amount(t, open(t, path, &bytes.Buffer{}), agent, nov); got < 0.29 || got > 0.31 {
		t.Errorf("the record reads %v after the cut, want 0.3", got)
	}
}

func TestTD01M72PCRCWABrokenLineOrAnotherFormatFromAnotherGuardBreaksTheRecord(t *testing.T) {
	for name, text := range map[string]string{
		"broken": "{nope\n" + `{"format":1}` + "\n",
		"format": `{"format":99,"kind":"settle"}` + "\n",
	} {
		path := filepath.Join(t.TempDir(), name+".jsonl")
		book := open(t, path, &bytes.Buffer{})
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := book.Append(entry(store.SpendSettle, "a/1", cents(0.2))); !errors.Is(err, store.ErrSpendUnreadable) {
			t.Errorf("%s: got %v, want the record unreadable", name, err)
		}
	}
}

func TestTD01M72PCRCWABookCountsTheRecordAgainWhenAnotherGuardReplacedIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	book := open(t, path, &bytes.Buffer{})
	if err := book.Append(entry(store.SpendSettle, "a/1", cents(0.2))); err != nil {
		t.Fatal(err)
	}
	write(t, path+".new", entry(store.SpendSettle, "b/1", cents(0.4)))
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	if err := book.Append(entry(store.SpendSettle, "a/2", cents(0.1))); err != nil {
		t.Fatal(err)
	}
	if got := amount(t, book, agent, nov); got < 0.49 || got > 0.51 {
		t.Errorf("the book counts %v, want the replaced record's 0.4 and its own 0.1", got)
	}
}

func TestTD01M72PCRCWAc31ASpendFileFromBeforeTheLockIsReadAndWrittenInTheSameFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	write(t, path, entry(store.SpendSettle, "old/1", cents(0.25)))
	book := open(t, path, &bytes.Buffer{})
	if err := book.Append(entry(store.SpendSettle, "new/1", cents(0.5))); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Clean(path))
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	for _, line := range lines {
		var e store.SpendEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil || e.Format != store.SpendFormat {
			t.Errorf("the line %q is not in the one spend format", line)
		}
	}
	if len(lines) != 2 || amount(t, open(t, path, &bytes.Buffer{}), agent, nov) != 0.75 {
		t.Errorf("the record holds %q, want both lines read as before", lines)
	}
}

func TestTD01M72PCRCWALockThatCannotBeTakenOrARecordReplacedByAFolderIsAnError(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "spend.jsonl")
	if err := os.Mkdir(path+".lock", 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := spend.Open(path, today(), slog.New(slog.DiscardHandler)); err == nil {
		t.Error("a record whose lock cannot be opened opened")
	}
	other := filepath.Join(folder, "other.jsonl")
	book := open(t, other, &bytes.Buffer{})
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if err := book.Append(entry(store.SpendSettle, "a/1", cents(0.1))); err != nil {
		t.Errorf("a record removed under the book gave %v, want the book to go on", err)
	}
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := book.Append(entry(store.SpendSettle, "a/2", cents(0.1))); err == nil {
		t.Error("a record replaced by a folder was written")
	}
}

func TestTD01M72PCRCWReservationsLeftOpenSettleInTheOrderTheyWereMade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spend.jsonl")
	first := open(t, path, &bytes.Buffer{})
	for _, call := range []string{"r1/type/2", "r1/type/1"} {
		if _, ok, err := first.Reserve(entry("", call, cents(0.1)), always); !ok || err != nil {
			t.Fatalf("reserve %v %v", ok, err)
		}
	}
	_ = first.Close()
	if got := amount(t, open(t, path, &bytes.Buffer{}), agent, nov); got < 0.19 || got > 0.21 {
		t.Errorf("the month holds %v, want both worst cases", got)
	}
}
