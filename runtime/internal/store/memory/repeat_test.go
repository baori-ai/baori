package memory_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const zendeskScope = "webhook:zendesk"

func at() time.Time {
	return time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
}

func record(key string, expires time.Time) store.Repeat {
	return store.Repeat{Scope: zendeskScope, Key: key, Digest: "d", RunID: "run_" + key, Expires: expires}
}

func TestARepeatRecordIsFoundBeforeItExpiresAndGoneAfter(t *testing.T) {
	m := memory.New()
	if err := m.SaveRepeat(record("a", at().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	found, ok, err := m.Repeat(zendeskScope, "a", at().Add(time.Hour-time.Second))
	if err != nil || !ok || found.RunID != "run_a" {
		t.Fatalf("before expiry: got %+v %v %v", found, ok, err)
	}
	if _, ok, _ := m.Repeat(zendeskScope, "a", at().Add(time.Hour)); ok {
		t.Error("an expired record was found")
	}
	if _, ok, _ := m.Repeat("other", "a", at()); ok {
		t.Error("a record was found under another scope")
	}
}

func TestAC17TheRepeatStoreStaysAtItsCapAndForgetsTheOldestFirst(t *testing.T) {
	m := memory.New()
	m.LimitRepeats(40)
	for i := range 500 {
		if err := m.SaveRepeat(record(fmt.Sprint(i), at().Add(time.Hour))); err != nil {
			t.Fatal(err)
		}
	}
	if m.Repeats() != 40 {
		t.Fatalf("holds %d records, want the cap of 40", m.Repeats())
	}
	if _, ok, _ := m.Repeat(zendeskScope, "499", at()); !ok {
		t.Error("the newest record was forgotten")
	}
	if _, ok, _ := m.Repeat(zendeskScope, "0", at()); ok {
		t.Error("the oldest record was kept")
	}
	m.LimitRepeats(10)
	if m.Repeats() != 10 {
		t.Errorf("holds %d after a lower cap, want 10", m.Repeats())
	}
}

func TestExpiredRecordsAreSweptOnAccessInSmallBatches(t *testing.T) {
	m := memory.New()
	for i := range 20 {
		_ = m.SaveRepeat(record(fmt.Sprint(i), at().Add(time.Minute)))
	}
	_ = m.SaveRepeat(record("live", at().Add(time.Hour)))
	for range 3 {
		if _, _, err := m.Repeat(zendeskScope, "none", at().Add(time.Minute)); err != nil {
			t.Fatalf("reading a repeat: %v", err)
		}
	}
	if m.Repeats() != 1 {
		t.Errorf("holds %d, want only the live record after three sweeps", m.Repeats())
	}
	_ = m.SaveRepeat(record("live", at().Add(2*time.Hour)))
	if m.Repeats() != 1 {
		t.Errorf("saving a held key again grew the store to %d", m.Repeats())
	}
}

func TestNFR3TheRepeatOrderStaysBoundedWhenRoutesHaveDifferentWindows(t *testing.T) {
	m := memory.New()
	m.LimitRepeats(2)
	if err := m.SaveRepeat(record("long", at().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	for i := range 50 {
		if err := m.SaveRepeat(record(fmt.Sprint(i), at().Add(time.Minute))); err != nil {
			t.Fatal(err)
		}
		if _, ok, _ := m.Repeat(zendeskScope, fmt.Sprint(i), at().Add(time.Minute)); ok {
			t.Fatalf("record %d was found after its window", i)
		}
	}
	if got := m.RepeatMarks(); got != m.Repeats() || got > 2 {
		t.Errorf("got %d entries in the order for %d records and a cap of 2", got, m.Repeats())
	}
}

func TestNFR3ARecordSavedAgainIsTheNewestAndOutlivesOlderOnes(t *testing.T) {
	m := memory.New()
	m.LimitRepeats(3)
	for _, saved := range []store.Repeat{
		record("long", at().Add(time.Hour)), record("a", at().Add(time.Minute)), record("b", at().Add(time.Hour)),
	} {
		if err := m.SaveRepeat(saved); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok, _ := m.Repeat(zendeskScope, "a", at().Add(time.Minute)); ok {
		t.Fatal("a was found after its window")
	}
	for _, key := range []string{"a", "c", "d"} {
		if err := m.SaveRepeat(record(key, at().Add(2*time.Hour))); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		key  string
		want bool
	}{{"long", false}, {"b", false}, {"a", true}, {"c", true}, {"d", true}}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			if _, got, _ := m.Repeat(zendeskScope, tc.key, at().Add(time.Minute)); got != tc.want {
				t.Errorf("got held %v, want %v", got, tc.want)
			}
		})
	}
}
