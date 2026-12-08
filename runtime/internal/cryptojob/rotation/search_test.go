package rotation_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func digestKeys(w *world) rotation.DigestKeyOf {
	return func(id cryptojob.KeyID) ([]byte, error) {
		material, ok := w.material[id]
		if !ok {
			return nil, cryptojob.ErrKeyNotFound
		}
		keys, err := memory.Derive(material)
		if err != nil {
			return nil, err
		}
		return keys.Digest, nil
	}
}

func TestAC48ErasureAndSubjectShowFindASubjectWrittenUnderAnOlderMemoryKey(t *testing.T) {
	back := fake.New()
	w := newWorld(t, back, 1)
	ctx, now := context.Background(), start().Add(3*day)
	subjects, err := rotation.Subjects(ctx, w.store, digestKeys(w), now, tenant, kind, "0")
	if err != nil || len(subjects) != 2 || subjects[0].SubjectDigest != digestOf(t, w.material[newID], "0") {
		t.Fatalf("subjects %+v (%v), want the digest under the new key first, then the old", subjects, err)
	}
	if _, err := sweepAt(w, back, nil).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := retirement(w, back, nil).Retire(ctx, w.memoryID); err != nil {
		t.Fatal(err)
	}
	subjects, err = rotation.Subjects(ctx, w.store, digestKeys(w), start().Add(5*day), tenant, kind, "0")
	if err != nil {
		t.Fatal(err)
	}
	shown, err := rotation.Find(ctx, back, subjects)
	if err != nil || len(shown) != 1 || shown[0].Key != w.keys[0] {
		t.Fatalf("subject show found %d records (%v), want the one under the older key", len(shown), err)
	}
	erased(t, back, subjects)
}

// erased erases a subject and checks the one record is gone.
func erased(t *testing.T, d wire.Driver, subjects []wire.Subject) {
	t.Helper()
	removed, err := rotation.Erase(context.Background(), d, subjects)
	if err != nil || removed != 1 {
		t.Fatalf("erasure removed %d (%v)", removed, err)
	}
	if left, _ := rotation.Find(context.Background(), d, subjects); len(left) != 0 {
		t.Fatalf("after erasure %d records are left", len(left))
	}
}

func TestAC48AFoundSubjectIsReKeyedInOneStepAndANewerRecordWins(t *testing.T) {
	back := fake.New()
	w := newWorld(t, back, 2)
	ctx, now := context.Background(), start().Add(3*day)
	old, _, _ := back.Get(ctx, w.keys[0])
	current := digestOf(t, w.material[newID], "0")
	result, err := rotation.Rekey(ctx, back, w.ring, now, old, current)
	if err != nil || result.Outcome != wire.OutcomeStored {
		t.Fatalf("re-keying: %+v (%v)", result, err)
	}
	moved := w.keys[0]
	moved.SubjectDigest = current
	record := movedHere(t, back, w.keys[0], moved)
	if id, _ := rotation.KeyOfValue(record.Body.Fields[field]); id != newID ||
		openAt(t, w.ring, now, moved, field, record.Body.Fields[field]) != `"`+valueOf(0)+`"` {
		t.Fatal("the re-keyed value is not under the new key and bound to the new digest")
	}
	second, _, _ := back.Get(ctx, w.keys[1])
	if lost, err := rotation.Rekey(ctx, back, w.ring, now, second, current); err != nil ||
		lost.Outcome != wire.OutcomeConflict {
		t.Fatalf("re-keying onto a newer record: %+v (%v), want the newer record to win", lost, err)
	}
	if kept := movedHere(t, back, w.keys[1], moved); kept.Version != record.Version {
		t.Fatal("the newer record did not win")
	}
}

// movedHere checks the record at from is gone and gives the one at to.
func movedHere(t *testing.T, d wire.Driver, from, to wire.Key) wire.Record {
	t.Helper()
	record, found, _ := d.Get(context.Background(), to)
	if _, left, _ := d.Get(context.Background(), from); left || !found {
		t.Fatalf("after re-keying the old record is left %v, the new one found %v", left, found)
	}
	return record
}

func TestAC48UpToEightOlderMemoryKeysAreKeptForTheSearch(t *testing.T) {
	seeded := seed(t)
	ctx := context.Background()
	for i := 1; i <= 10; i++ {
		from := start().Add(time.Duration(i) * day)
		if err := seeded.store.Add(ctx, keystore.Entry{
			ID: cryptojob.KeyID(fmt.Sprintf("s1:k%02d", i)), Algorithm: loaded(t).Sealing.Cipher,
			Purpose: keystore.PurposeMemorySeal, Generation: fmt.Sprint(i), ValidFrom: from, AnnounceAt: &from,
		}, randomBytes(t, 32)); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := rotation.Kept(ctx, seeded.store, start().Add(9*day))
	if err != nil || len(kept) != 1+rotation.MaxOlderKeys || rotation.MaxOlderKeys != 8 || kept[0].ID != "s1:k09" {
		t.Fatalf("kept %d keys (%v), want the current one and 8 older, none not yet announced", len(kept), err)
	}
}

func TestAC48TheSearchStopsWhenTheStoreOrDriverFails(t *testing.T) {
	ctx := context.Background()
	back := fake.New()
	w := newWorld(t, back, 1)
	now := start().Add(3 * day)
	if _, err := rotation.Subjects(ctx, brokenStore{Store: w.store, fail: "List"}, digestKeys(w), now, tenant,
		kind, "0"); !errors.Is(err, errDown) {
		t.Fatalf("a store that cannot list: %v", err)
	}
	noKeys := func(cryptojob.KeyID) ([]byte, error) { return nil, errDown }
	if _, err := rotation.Subjects(ctx, w.store, noKeys, now, tenant, kind, "0"); !errors.Is(err, errDown) {
		t.Fatalf("no digest key: %v", err)
	}
	subjects, _ := rotation.Subjects(ctx, w.store, digestKeys(w), now, tenant, kind, "0")
	if _, err := rotation.Find(ctx, &brokenDriver{Driver: back, fail: "ListSubject", from: 1}, subjects); err == nil {
		t.Fatal("a failing list was taken as empty")
	}
	if _, err := rotation.Erase(ctx, &brokenDriver{Driver: back, fail: "DeleteSubject", from: 1}, subjects); err == nil {
		t.Fatal("a failing erase was taken as done")
	}
}
