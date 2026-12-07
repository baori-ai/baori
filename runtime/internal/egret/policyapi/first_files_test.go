package policyapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestFirstPolicyFilesThatAreAFolderOrHaveNoBundleStopEnrolment proves a policy path that names a folder, a policy
// file whose bundle file is missing, and a bundle file that holds no bundle each stop enrolment and store nothing.
func TestFirstPolicyFilesThatAreAFolderOrHaveNoBundleStopEnrolment(t *testing.T) {
	first, second := newTestKey(t), newTestKey(t)
	policy := signedPolicy(t, policyOfKeys(1, "", first, second), first)
	files := writeSigned(t, policy.Payload, policy.Bundle)
	folder := Files{Policy: t.TempDir(), Bundle: files.Bundle}
	noBundle := Files{Policy: files.Policy, Bundle: filepath.Join(t.TempDir(), "gone.sigstore.json")}
	notABundle := writeSigned(t, policy.Payload, policy.Payload)
	cases := map[string]Files{"a folder": folder, "no bundle": noBundle, "not a bundle": notABundle}
	for name, named := range cases {
		store := &memoryStore{}
		if err := installOn(store).Run(context.Background(), named); err == nil || len(store.history) != 0 {
			t.Fatalf("%s passed with %v and stored %d", name, err, len(store.history))
		}
	}
	if _, err := os.Stat(files.Policy); err != nil {
		t.Fatalf("the policy file went: %v", err)
	}
}
