package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func personalShape() memory.Shape {
	return memory.Shape{Personal: map[string]bool{email: true}}
}

func TestMemoryRetentionIsAYearForPersonalFieldsAndNoneOtherwise(t *testing.T) {
	at := start()
	if got := memory.Expires(personalShape(), 0, at); got == nil || !got.Equal(at.AddDate(1, 0, 0)) {
		t.Fatalf("a personal memory expires at %v", got)
	}
	if got := memory.Expires(memory.Shape{}, 0, at); got != nil {
		t.Fatalf("a memory with no personal field expires at %v", got)
	}
	if got := memory.Expires(memory.Shape{}, 30, at); got == nil || !got.Equal(at.AddDate(0, 0, 30)) {
		t.Fatalf("keepDays 30 expires at %v", got)
	}
}

func TestMemoryRetentionRestartsOnAWriteAndARecallDoesNotExtendIt(t *testing.T) {
	driver := newMapDriver()
	key := memory.KeyOf(notes, customer, "abc")
	driver.put(key, memory.Expires(personalShape(), 10, start()))
	removed, _ := memory.Sweep(context.Background(), driver, memory.DefaultTenant, start().AddDate(0, 0, 9))
	if removed != 0 {
		t.Fatalf("removed %d before the date", removed)
	}
	if _, found, _ := driver.Get(context.Background(), key); !found {
		t.Fatal("the recall did not find the record")
	}
	driver.put(key, memory.Expires(personalShape(), 10, start().AddDate(0, 0, 9)))
	removed, err := memory.Sweep(context.Background(), driver, memory.DefaultTenant, start().AddDate(0, 0, 11))
	if err != nil || removed != 0 {
		t.Fatalf("a record written again on day 9 was removed on day 11: %d, %v", removed, err)
	}
	removed, err = memory.Sweep(context.Background(), driver, memory.DefaultTenant, start().AddDate(0, 0, 20))
	if err != nil || removed != 1 {
		t.Fatalf("removed %d on day 20, %v", removed, err)
	}
}

func TestMemoryASweepThatTheStoreFailsSaysSo(t *testing.T) {
	driver := newMapDriver()
	driver.failScan = true
	if _, err := memory.Sweep(context.Background(), driver, memory.DefaultTenant, start()); !errors.Is(err, errDown) {
		t.Fatalf("got %v", err)
	}
	driver = newMapDriver()
	driver.put(memory.KeyOf(notes, customer, "abc"), memory.Expires(memory.Shape{}, 1, start()))
	driver.failDrop = true
	_, err := memory.Sweep(context.Background(), driver, memory.DefaultTenant, start().AddDate(0, 0, 2))
	if !errors.Is(err, errDown) {
		t.Fatalf("got %v", err)
	}
}

func subjectOf(digest string) wire.Subject {
	return wire.Subject{Tenant: memory.DefaultTenant, SubjectKind: customer, SubjectDigest: digest}
}

func TestMemoryGuard6TheMarkerHoldsOnlyTheDigestAndIsSetOnce(t *testing.T) {
	driver := newMapDriver()
	ctx := context.Background()
	if marked, err := memory.Marked(ctx, driver, subjectOf("abc")); marked || err != nil {
		t.Fatalf("an unmarked subject: %v, %v", marked, err)
	}
	for range 2 {
		if err := memory.Mark(ctx, driver, subjectOf("abc"), start()); err != nil {
			t.Fatalf("marking: %v", err)
		}
	}
	if marked, _ := memory.Marked(ctx, driver, subjectOf("abc")); !marked || len(driver.records) != 1 {
		t.Fatalf("marked %v, %d records", marked, len(driver.records))
	}
	record := driver.records[wire.Key{
		Tenant: memory.DefaultTenant, Memory: memory.MarkerMemory, SubjectKind: customer, SubjectDigest: "abc",
	}]
	if record.Version != 1 || len(record.Body.Fields) != 0 {
		t.Fatalf("the marker holds %+v", record)
	}
}

func TestMemoryGuard6AMarkerTheStoreCannotReadOrSetFails(t *testing.T) {
	driver := newMapDriver()
	driver.failGet = true
	if _, err := memory.Marked(context.Background(), driver, subjectOf("abc")); !errors.Is(err, errDown) {
		t.Fatalf("got %v", err)
	}
	driver = newMapDriver()
	driver.failPut = true
	if err := memory.Mark(context.Background(), driver, subjectOf("abc"), start()); !errors.Is(err, errDown) {
		t.Fatalf("got %v", err)
	}
}

func TestMemoryARecordIsExpiredOnlyAfterItsDate(t *testing.T) {
	at := start()
	record := wire.Record{Expires: &at}
	if memory.Expired(record, at) || !memory.Expired(record, at.Add(time.Nanosecond)) ||
		memory.Expired(wire.Record{}, at.AddDate(10, 0, 0)) {
		t.Fatal("expiry is not strictly after the date")
	}
}
