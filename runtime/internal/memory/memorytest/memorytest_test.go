package memorytest_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
)

// recorder is a T that keeps what a helper failed with instead of stopping the test.
type recorder struct{ failed []string }

func (*recorder) Helper() {}

func (r *recorder) Fatal(args ...any) {
	for _, arg := range args {
		if err, ok := arg.(error); ok {
			r.failed = append(r.failed, err.Error())
		}
	}
}

// @obligation AC-6
// TestTheHelpersGiveTheValueOrFailTheTestWithTheRefusal proves each helper gives the value for a real key and fails
// the test with the refusal's sentence, never a panic, for an empty one.
func TestTheHelpersGiveTheValueOrFailTheTestWithTheRefusal(t *testing.T) {
	root := bytes.Repeat([]byte{7}, 32)
	if keys := memorytest.Derive(t, root); len(keys.Digest) != 32 {
		t.Fatalf("a real key derived %d digest key bytes", len(keys.Digest))
	}
	if digest := memorytest.Digest(t, root, "customer", "c-42"); !strings.HasPrefix(digest, "hmac-sha256:") {
		t.Fatalf("a real key gave digest %q", digest)
	}
	if fingerprint := memorytest.Fingerprint(t, root, "customer", "hmac-sha256:aa"); !strings.HasPrefix(
		string(fingerprint), "sha256:") {
		t.Fatalf("a real salt gave fingerprint %q", fingerprint)
	}
	r := &recorder{}
	memorytest.Derive(r, nil)
	memorytest.Digest(r, nil, "customer", "c-42")
	memorytest.Fingerprint(r, nil, "customer", "hmac-sha256:aa")
	if len(r.failed) != 3 || !strings.Contains(r.failed[0], "memory key is empty") ||
		!strings.Contains(r.failed[2], "salt is empty") {
		t.Fatalf("an empty key failed with %q", r.failed)
	}
}
