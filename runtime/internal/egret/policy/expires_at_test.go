package policy

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-12
// TestAC12TheSummaryReportsWhenThePolicyExpires proves the observed summary carries the policy's expires_at in Unix
// seconds in UTC, whatever offset the policy writes it in, and that Expired is unchanged.
func TestAC12TheSummaryReportsWhenThePolicyExpires(t *testing.T) {
	for _, c := range []struct {
		name, written string
		want          int64
	}{
		{"utc", "2027-06-01T09:00:00.000Z", time.Date(2027, 6, 1, 9, 0, 0, 0, time.UTC).Unix()},
		{"offset", "2027-06-01T11:00:00+02:00", time.Date(2027, 6, 1, 9, 0, 0, 0, time.UTC).Unix()},
		{"unreadable", "next year", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			policy := basePolicy(newRing(t))
			policy.ExpiresAt = contract.UtcTime(c.written)
			payload := payloadOf(t, policy)
			summary, err := SummaryOf(chain.Signed{Digest: chain.DigestOf(payload), Payload: payload})
			if err != nil || summary.ExpiresAt != c.want || summary.Expired {
				t.Fatalf("got %+v %v, want expires_at %d and not expired", summary, err, c.want)
			}
		})
	}
}
