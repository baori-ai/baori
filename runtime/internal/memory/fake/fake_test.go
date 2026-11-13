package fake_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

const tenant = "default"

func keyOf(memory, digest string) wire.Key {
	return wire.Key{Tenant: tenant, Memory: memory, SubjectKind: "customer", SubjectDigest: digest}
}

func TestMemoryFakeStoresByVersionAndOneOfTwoWritersWins(t *testing.T) {
	ctx := context.Background()
	d := fake.New()
	if d.Declare().Durable || d.Declare().Driver != fake.Name {
		t.Fatalf("declared %+v", d.Declare())
	}
	first, _ := d.PutIfVersion(ctx, wire.Put{Key: keyOf("notes", "a")})
	late, _ := d.PutIfVersion(ctx, wire.Put{Key: keyOf("notes", "a")})
	if first.Outcome != wire.OutcomeStored || late.Outcome != wire.OutcomeConflict || late.Version != 1 {
		t.Fatalf("got %+v and %+v", first, late)
	}
	if record, found, _ := d.Get(ctx, keyOf("notes", "a")); !found || record.Version != 1 {
		t.Fatalf("got %+v", record)
	}
}

func TestMemoryFakeListsDeletesScansAndCountsPerTenantAndSubject(t *testing.T) {
	ctx := context.Background()
	d := fake.New()
	now := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	for _, key := range []wire.Key{keyOf("notes", "a"), keyOf("visits", "a"), keyOf("notes", "b")} {
		_, _ = d.PutIfVersion(ctx, wire.Put{Key: key, Expires: &past})
	}
	subject := wire.Subject{Tenant: tenant, SubjectKind: "customer", SubjectDigest: "a"}
	if listed, _ := d.ListSubject(ctx, subject); len(listed) != 2 || listed[0].Key.Memory != "notes" {
		t.Fatalf("listed %+v", listed)
	}
	if keys, _ := d.ScanExpired(ctx, wire.Scan{Tenant: tenant, Now: now, Limit: 2}); len(keys) != 2 {
		t.Fatalf("scanned %v", keys)
	}
	if n, _ := d.Count(ctx, wire.CountOf{Tenant: tenant, Memory: "notes"}); n != 2 {
		t.Fatalf("counted %d", n)
	}
	if n, _ := d.DeleteSubject(ctx, subject); n != 2 {
		t.Fatalf("deleted %d", n)
	}
	if n, _ := d.Delete(ctx, keyOf("notes", "b")); n != 1 {
		t.Fatalf("deleted %d", n)
	}
	if n, _ := d.Delete(ctx, keyOf("notes", "b")); n != 0 {
		t.Fatalf("deleted %d again", n)
	}
}
