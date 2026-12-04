package main

import (
	"bytes"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/fixit"
)

// @obligation AC-704
// TestAC704AnAppendedPolicyEndsTheFixLoopsWaitOnTheEnvironmentsItNames proves the policy route's Appended hook ends the
// wait of an environment the newly signed policy names, so a person who re-signs the policy unblocks the fix loop
// without a release (A-18). A payload that is no policy clears nothing.
func TestAC704AnAppendedPolicyEndsTheFixLoopsWaitOnTheEnvironmentsItNames(t *testing.T) {
	tries, err := fixit.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for _, environment := range []string{stagingEnv, "preview"} {
		if err := tries.WaitOnPerson(ctx, environment); err != nil {
			t.Fatal(err)
		}
	}
	var log bytes.Buffer
	policySigned(tries, chain.Signed{Payload: []byte("{")}, &log)
	if waiting, _ := tries.WaitingOnPerson(ctx, stagingEnv); !waiting {
		t.Fatal("a payload that is no policy ended the wait")
	}
	policySigned(tries, signed(t, policyWith(2, "", newSigningKey(t))), &log)
	staging, _ := tries.WaitingOnPerson(ctx, stagingEnv)
	preview, _ := tries.WaitingOnPerson(ctx, "preview")
	if staging || !preview || log.Len() != 0 {
		t.Fatalf("after a signed policy naming %s: it waits %v, preview waits %v, log %q", stagingEnv, staging, preview,
			log.String())
	}
}
