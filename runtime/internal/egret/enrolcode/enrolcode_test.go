package enrolcode

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

func redeemGives(t *testing.T, r *Registry, environment, code string, at time.Time, want error) {
	t.Helper()
	err := r.Redeem(environment, code, "pk", at)
	if want == nil && err != nil || want != nil && !errors.Is(err, want) {
		t.Fatalf("redeeming in %s gave %v, want %v", environment, err, want)
	}
}

// @obligation AC-15
// TestRegistryRefusesEachMisuseWithAnAudit proves the registry keeps codes by hash alone, refuses an unknown, a used,
// an expired and a rate-limited code with an audit record, and completes an enrolment only on matching fingerprints.
func TestRegistryRefusesEachMisuseWithAnAudit(t *testing.T) {
	r := New()
	now := time.Unix(100, 0)
	code := r.Issue("e", now)
	if stored := r.Stored(); len(stored) != 1 || stored[0] == code {
		t.Fatalf("the code was not kept as a hash: %v", stored)
	}
	redeemGives(t, r, "other", code, now, ErrUnknown)
	redeemGives(t, r, "e", code, now, nil)
	redeemGives(t, r, "e", code, now, egret.ErrCodeUsed)
	redeemGives(t, r, "x", r.Issue("x", now), now.Add(DefaultTTL), egret.ErrCodeExpired)
	for i := 0; i < DefaultAttempts; i++ {
		_ = r.Redeem("y", "guess", "pk", now)
	}
	redeemGives(t, r, "y", "guess", now, egret.ErrCodeRateLimited)
	confirmOnlyOnMatch(t, r, now)
	if len(r.Audit()) < 7 {
		t.Fatalf("not every outcome was audited: %+v", r.Audit())
	}
}

func confirmOnlyOnMatch(t *testing.T, r *Registry, now time.Time) {
	t.Helper()
	if !errors.Is(r.Confirm("e", "a", "b", "a", "c", now), egret.ErrFingerprintMismatch) {
		t.Fatalf("one wrong fingerprint confirmed")
	}
	if r.Confirm("e", "a", "b", "a", "b", now) != nil {
		t.Fatalf("matching fingerprints did not confirm")
	}
	if !errors.Is(r.Confirm("none", "", "", "", "", now), ErrUnknown) {
		t.Fatalf("an absent enrolment was confirmed")
	}
	if p, ok := r.Enrolment("e"); !ok || !p.Confirmed {
		t.Fatalf("the enrolment did not complete")
	}
	if _, ok := r.Enrolment("none"); ok {
		t.Fatalf("an absent enrolment was found")
	}
}
