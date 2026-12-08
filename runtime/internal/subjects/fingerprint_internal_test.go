package subjects

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// @obligation AC-6
// TestAFingerprintUnderASuiteNotStartedGivesTheJobsRefusalNotTheEmptySaltSentence proves a keyedDigest job that
// cannot run, as one whose suite is not started, refuses the fingerprint with its own error, never ErrEmptySalt and
// never a panic.
func TestAFingerprintUnderASuiteNotStartedGivesTheJobsRefusalNotTheEmptySaltSentence(t *testing.T) {
	notStarted := func(cryptojob.SecretKey, []byte) ([]byte, error) { return nil, cryptojob.ErrNotBuilt }
	got, err := fingerprintWith(notStarted, []byte("a salt of its own"), "customer", "hmac-sha256:aa")
	if !errors.Is(err, cryptojob.ErrNotBuilt) || errors.Is(err, ErrEmptySalt) || got != "" {
		t.Fatalf("a suite not started gave %q, %v", got, err)
	}
}
