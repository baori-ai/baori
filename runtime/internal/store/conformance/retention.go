package conformance

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// Retention runs the retention scan on a durable memory records driver: records at their expiry, one second before
// it and one erased, scanned on a fixed clock before and after a restart.
func Retention(t *testing.T, fresh func() wire.Driver, restart func(wire.Driver) wire.Driver) {
	t.Helper()
	retentionOn(suite.Of(t), fresh, restart)
}

func retentionOn(t suite.T, fresh func() wire.Driver, restart func(wire.Driver) wire.Driver) {
	t.Helper()
	t.Run("22 AC-10 only the due record is scanned and the erased one stays gone across a restart", func(t suite.T) {
		retained(t, fresh, restart)
	})
}

func recordKey(digest string) wire.Key {
	return wire.Key{Tenant: tenantA, Memory: "notes", SubjectKind: "customer", SubjectDigest: digest}
}

func putRecord(t suite.T, d wire.Driver, digest string, expires time.Time) {
	t.Helper()
	body := wire.Body{Fields: map[string]any{"topic": "refund"}, Envelope: wire.Envelope{Written: noon()}}
	result, err := d.PutIfVersion(context.Background(), wire.Put{Key: recordKey(digest), Expires: &expires, Body: body})
	if err != nil || result.Outcome != wire.OutcomeStored {
		t.Fatalf("put %s gave %+v (%v)", digest, result, err)
	}
}

func retained(t suite.T, fresh func() wire.Driver, restart func(wire.Driver) wire.Driver) {
	t.Helper()
	d := fresh()
	putRecord(t, d, "due", noon().Add(-time.Nanosecond))
	putRecord(t, d, "at-expiry", noon())
	putRecord(t, d, "second-before", noon().Add(time.Second))
	putRecord(t, d, "erased", noon().Add(-time.Hour))
	if n, err := d.Delete(context.Background(), recordKey("erased")); err != nil || n != 1 {
		t.Fatalf("erase removed %d (%v)", n, err)
	}
	scanned(t, d)
	d = restart(d)
	scanned(t, d)
	if _, found, err := d.Get(context.Background(), recordKey("erased")); err != nil || found {
		t.Fatalf("the erased record came back (%v)", err)
	}
}

func scanned(t suite.T, d wire.Driver) {
	t.Helper()
	keys, err := d.ScanExpired(context.Background(), wire.Scan{Tenant: tenantA, Now: noon()})
	if err != nil || !reflect.DeepEqual(keys, []wire.Key{recordKey("due")}) {
		t.Fatalf("the scan on the clock at noon gave %+v (%v)", keys, err)
	}
}
