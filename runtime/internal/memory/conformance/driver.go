// Package conformance is the memory suite of design section 5.6: nine checks any driver passes on the seven calls of
// memory: 1, and ten checks of the guard run once against the fake driver. Each check is a named subtest.
package conformance

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// Harness makes the driver under test. Restart opens the same store again after the process stopped; it is nil for a
// driver that declares itself not durable.
type Harness struct {
	Fresh   func() wire.Driver
	Restart func(wire.Driver) wire.Driver
}

const (
	tenantA    = "tenant-a"
	tenantB    = "tenant-b"
	notes      = "customer-notes"
	orders     = "order-notes"
	kind       = "customer"
	topicField = "lastTopic"
	agentName  = "refund"
)

func noonOf() time.Time {
	return time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
}

func keyOf(tenant, memoryName, digest string) wire.Key {
	return wire.Key{Tenant: tenant, Memory: memoryName, SubjectKind: kind, SubjectDigest: digest}
}

// bodyOf is a record body whose envelope carries a learned entry's learning block, so every check also holds a driver
// to storing the hooks of the learning loop as they are.
func bodyOf(topic string) wire.Body {
	return wire.Body{Fields: map[string]any{topicField: topic}, Envelope: wire.Envelope{
		Written: noonOf(), Run: "run_1", Agent: agentName, Trust: map[string]string{topicField: wire.TrustTrusted},
		Ops: []string{"op-1"}, Learning: &wire.Learning{
			State: "waiting", Origin: "learned", Lesson: "L-01M80000000000000000000001",
			Evidence: []string{"three runs failed the same way"}, ApprovedBy: "ops-lead", EntryVersion: 1,
		},
	}}
}

func put(t suite.T, d wire.Driver, key wire.Key, expected int, expires *time.Time) wire.PutResult {
	t.Helper()
	result, err := d.PutIfVersion(context.Background(), wire.Put{
		Key: key, Expected: expected, Expires: expires,
		Body: bodyOf(agentName),
	})
	if err != nil {
		t.Fatalf("putIfVersion: %v", err)
	}
	return result
}

// Driver runs the nine driver checks.
func Driver(t *testing.T, h Harness) {
	t.Helper()
	driverAll(suite.Of(t), h)
}

func driverAll(t suite.T, h Harness) {
	t.Helper()
	t.Run("1 what is put comes back unchanged with its version", func(t suite.T) { putComesBack(t, h.Fresh()) })
	t.Run("2 of two writers on one version exactly one wins", func(t suite.T) { oneWriterWins(t, h.Fresh()) })
	t.Run("3 two tenants never see each other's records", func(t suite.T) { tenantsApart(t, h.Fresh()) })
	t.Run("4 delete subject removes everything about it in its tenant only", func(t suite.T) {
		deleteSubject(t, h.Fresh())
	})
	t.Run("5 list subject returns everything about it in its tenant only", func(t suite.T) {
		listSubject(t, h.Fresh())
	})
	t.Run("6 scan expired returns only what is past its date", func(t suite.T) { scanExpired(t, h.Fresh()) })
	t.Run("7 count is correct per memory and per tenant", func(t suite.T) { counted(t, h.Fresh()) })
	t.Run("8 a durable driver keeps everything across a restart", func(t suite.T) { restarted(t, h) })
	t.Run("9 the driver never receives a personal field in clear", func(t suite.T) { neverClear(t, h.Fresh()) })
}

func putComesBack(t suite.T, d wire.Driver) {
	t.Helper()
	key := keyOf(tenantA, notes, "d1")
	stored := put(t, d, key, 0, nil)
	record, found, err := d.Get(context.Background(), key)
	if err != nil || !found || stored.Outcome != wire.OutcomeStored || record.Version != stored.Version ||
		!reflect.DeepEqual(record.Body, bodyOf(agentName)) {
		t.Fatalf("got %+v found %v err %v after %+v", record, found, err, stored)
	}
}

// writerRounds is how many times the writers race, every round on a fresh key behind one barrier.
const writerRounds = 100

func oneWriterWins(t suite.T, d wire.Driver) {
	t.Helper()
	for round := range writerRounds {
		key := keyOf(tenantA, notes, fmt.Sprintf("d%d", round))
		first := raceWriters(t, d, key, 0)
		raceWriters(t, d, key, first)
	}
}

// raceWriters releases two writers on one expected version together and checks exactly one stored, the other got a
// conflict, and the record holds the winner's body. It gives the version the winner stored.
func raceWriters(t suite.T, d wire.Driver, key wire.Key, expected int) int {
	t.Helper()
	var results [2]wire.PutResult
	var errs [2]error
	var started, done sync.WaitGroup
	barrier := make(chan struct{})
	for who := range 2 {
		started.Add(1)
		done.Go(func() {
			started.Done()
			<-barrier
			results[who], errs[who] = d.PutIfVersion(context.Background(), wire.Put{
				Key: key, Expected: expected, Body: bodyOf(fmt.Sprintf("writer-%d", who)),
			})
		})
	}
	started.Wait()
	close(barrier)
	done.Wait()
	if err := errors.Join(errs[0], errs[1]); err != nil {
		t.Fatalf("%s from %d: a writer failed: %v", key.SubjectDigest, expected, err)
	}
	winner, won := winnerOf(results)
	if !won {
		t.Fatalf("%s from %d: want one stored and one conflict, got %+v", key.SubjectDigest, expected, results)
	}
	record, found, err := d.Get(context.Background(), key)
	if err != nil || !found || record.Version != results[winner].Version ||
		!reflect.DeepEqual(record.Body, bodyOf(fmt.Sprintf("writer-%d", winner))) {
		t.Fatalf("%s from %d: the record is %+v (found %v, err %v), want the body of writer %d", key.SubjectDigest,
			expected, record, found, err, winner)
	}
	return results[winner].Version
}

// winnerOf says which of two writers stored, when exactly one stored and the other got a conflict.
func winnerOf(results [2]wire.PutResult) (int, bool) {
	first, second := results[0].Outcome, results[1].Outcome
	switch {
	case first == wire.OutcomeStored && second == wire.OutcomeConflict:
		return 0, true
	case first == wire.OutcomeConflict && second == wire.OutcomeStored:
		return 1, true
	default:
		return 0, false
	}
}

func tenantsApart(t suite.T, d wire.Driver) {
	t.Helper()
	put(t, d, keyOf(tenantA, notes, "d1"), 0, nil)
	if _, found, _ := d.Get(context.Background(), keyOf(tenantB, notes, "d1")); found {
		t.Fatal("tenant b read a record of tenant a")
	}
	listed, _ := d.ListSubject(context.Background(), wire.Subject{Tenant: tenantB, SubjectKind: kind, SubjectDigest: "d1"})
	if len(listed) != 0 {
		t.Fatalf("tenant b listed %d records of tenant a", len(listed))
	}
}

func subjectOf(tenant, digest string) wire.Subject {
	return wire.Subject{Tenant: tenant, SubjectKind: kind, SubjectDigest: digest}
}

func fill(t suite.T, d wire.Driver) {
	t.Helper()
	for _, key := range []wire.Key{
		keyOf(tenantA, notes, "d1"), keyOf(tenantA, orders, "d1"), keyOf(tenantA, notes, "d2"),
		keyOf(tenantB, notes, "d1"),
	} {
		put(t, d, key, 0, nil)
	}
}

func deleteSubject(t suite.T, d wire.Driver) {
	t.Helper()
	fill(t, d)
	removed, err := d.DeleteSubject(context.Background(), subjectOf(tenantA, "d1"))
	left, _ := d.ListSubject(context.Background(), subjectOf(tenantA, "d1"))
	other, _ := d.ListSubject(context.Background(), subjectOf(tenantB, "d1"))
	kept, _ := d.ListSubject(context.Background(), subjectOf(tenantA, "d2"))
	if err != nil || removed != 2 || len(left) != 0 || len(other) != 1 || len(kept) != 1 {
		t.Fatalf("removed %d (%v), left %d, tenant b %d, other subject %d", removed, err, len(left), len(other),
			len(kept))
	}
}

func listSubject(t suite.T, d wire.Driver) {
	t.Helper()
	fill(t, d)
	listed, err := d.ListSubject(context.Background(), subjectOf(tenantA, "d1"))
	if err != nil || len(listed) != 2 {
		t.Fatalf("listed %d records (%v), want the two of tenant a", len(listed), err)
	}
	for _, record := range listed {
		if record.Key.Tenant != tenantA || record.Key.SubjectDigest != "d1" {
			t.Fatalf("listed %+v", record.Key)
		}
	}
}

func scanExpired(t suite.T, d wire.Driver) {
	t.Helper()
	past, now, future := noonOf().Add(-time.Hour), noonOf(), noonOf().Add(time.Hour)
	put(t, d, keyOf(tenantA, notes, "old"), 0, &past)
	put(t, d, keyOf(tenantA, notes, "at"), 0, &now)
	put(t, d, keyOf(tenantA, notes, "new"), 0, &future)
	put(t, d, keyOf(tenantA, notes, "kept"), 0, nil)
	put(t, d, keyOf(tenantB, notes, "old"), 0, &past)
	keys, err := d.ScanExpired(context.Background(), wire.Scan{Tenant: tenantA, Now: noonOf()})
	if err != nil || len(keys) != 1 || keys[0] != keyOf(tenantA, notes, "old") {
		t.Fatalf("scanned %v (%v)", keys, err)
	}
}

func counted(t suite.T, d wire.Driver) {
	t.Helper()
	fill(t, d)
	all, errAll := d.Count(context.Background(), wire.CountOf{Tenant: tenantA})
	one, errOne := d.Count(context.Background(), wire.CountOf{Tenant: tenantA, Memory: notes})
	other, errOther := d.Count(context.Background(), wire.CountOf{Tenant: tenantB})
	if errAll != nil || errOne != nil || errOther != nil || all != 3 || one != 2 || other != 1 {
		t.Fatalf("counted %d, %d of %s and %d in tenant b", all, one, notes, other)
	}
}

func restarted(t suite.T, h Harness) {
	t.Helper()
	d := h.Fresh()
	if !d.Declare().Durable || h.Restart == nil {
		t.Skip("skipped: not durable")
	}
	put(t, d, keyOf(tenantA, notes, "d1"), 0, nil)
	again := h.Restart(d)
	if _, found, err := again.Get(context.Background(), keyOf(tenantA, notes, "d1")); err != nil || !found {
		t.Fatalf("after a restart the record is gone (%v)", err)
	}
}

// recorder keeps every body a driver is handed.
type recorder struct {
	wire.Driver
	puts []wire.Body
}

func (r *recorder) PutIfVersion(ctx context.Context, p wire.Put) (wire.PutResult, error) {
	r.puts = append(r.puts, p.Body)
	return r.Driver.PutIfVersion(ctx, p)
}

func neverClear(t suite.T, d wire.Driver) {
	t.Helper()
	seen := &recorder{Driver: d}
	store := storeOver(t, seen, false)
	email := "ann@example.com"
	line := lineOf(remember, "op-1")
	line.With = map[string]any{"email": email, topicField: agentName}
	if _, err := memorystep.Run(context.Background(), store, line); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(seen.puts)
	if len(seen.puts) == 0 || strings.Contains(string(data), email) {
		t.Fatalf("the driver was handed %s", data)
	}
}

func storeOver(t suite.T, d wire.Driver, isReal bool) *memorystep.Store {
	t.Helper()
	key, err := memory.SessionKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := memory.NewSealer(key, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &memorystep.Store{Driver: d, Name: d.Declare().Driver, Key: key, Sealer: sealer, Real: isReal}
}
