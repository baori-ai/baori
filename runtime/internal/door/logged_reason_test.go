package door

import "testing"

// @obligation AC-3
// TestAC3LoggedReasonIsAlwaysAFixedReason proves the reason a refused delivery is logged under comes from the door's
// own list: every fixed reason logs as itself, and a reason holding anything else, such as a header value, logs as
// refused.
func TestAC3LoggedReasonIsAlwaysAFixedReason(t *testing.T) {
	for _, known := range reasons() {
		if got := (Received{Reason: known}).LoggedReason(); got != known {
			t.Errorf("%q logged as %q", known, got)
		}
	}
	for _, other := range []string{"", "sha256=5f1c9a", "Bearer key-value-4c4c", "signature not verified "} {
		if got := (Received{Reason: other}).LoggedReason(); got != reasonRefused {
			t.Errorf("%q logged as %q, want %q", other, got, reasonRefused)
		}
	}
}
