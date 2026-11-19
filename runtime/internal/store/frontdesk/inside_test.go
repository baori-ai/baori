package frontdesk_test

import (
	"context"
	"errors"
	"testing"
	"time"

	deskconformance "github.com/baori-ai/baori/runtime/internal/store/conformance/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// AC-1 AC-7: the front desk conformance suite passes on the in-process desk, the backend of --store memory.
func TestAC1FrontDeskConformanceOnTheInProcessDesk(t *testing.T) {
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(_ *testing.T, now func() time.Time) frontdesk.Desk {
		return frontdesk.NewInside(now)
	}})
}

// AC-7: a full in-process desk sweeps expired items and refuses a new key while live items fill it.
func TestAC7AFullInProcessDeskSweepsThenRefusesANewKey(t *testing.T) {
	at := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	desk := frontdesk.NewInside(func() time.Time { return at })
	desk.Limit(2)
	put := func(name string, expires time.Time) error {
		_, err := desk.Put(context.Background(), frontdesk.Put{Item: frontdesk.Item{
			Key: frontdesk.Key{Tenant: "t1", Kind: frontdesk.ShortAnswer, Name: name}, Value: []byte(`1`),
			ExpiresAt: expires,
		}})
		return err
	}
	if err := errors.Join(put("a", at.Add(time.Second)), put("b", at.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	at = at.Add(time.Second)
	if err := put("c", at.Add(time.Hour)); err != nil || desk.Len() != 2 {
		t.Fatalf("the expired item was not swept to make room: %v, %d held", err, desk.Len())
	}
	if err := put("d", at.Add(time.Hour)); !errors.Is(err, frontdesk.ErrUnreachable) {
		t.Fatalf("a full desk gave %v, want it to fail closed", err)
	}
	k := frontdesk.Key{Tenant: "t1", Kind: frontdesk.RateLimit, Name: "e"}
	if _, err := desk.Increment(context.Background(), k, 1, at.Add(time.Hour)); !errors.Is(err, frontdesk.ErrUnreachable) {
		t.Fatalf("a full desk counted a new key: %v", err)
	}
}
