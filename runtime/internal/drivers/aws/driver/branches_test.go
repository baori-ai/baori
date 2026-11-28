package driver_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/split"
)

// @obligation AC-15
// TestAC15TheRuntimeRoleMayInvokeOnlyTheFunctionsOwnARNAndItsOwnVersions reads the self-invoke policy attach writes on
// the runtime role: one statement, lambda:InvokeFunction only, on exactly the environment's own function ARN and that
// ARN followed by ":*" (its own versions), so a branch wake reaches the parent's version and no other function.
func TestAC15TheRuntimeRoleMayInvokeOnlyTheFunctionsOwnARNAndItsOwnVersions(t *testing.T) {
	fake, _, ref := deployed(t)
	document := fake.policies["baori-runtime-"+region+"/"+ref.ID+"-self-invoke"]
	var policy struct {
		Statement []struct {
			Effect    string   `json:"Effect"`
			Action    string   `json:"Action"`
			Resource  []string `json:"Resource"`
			Condition any      `json:"Condition"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(document), &policy); err != nil {
		t.Fatalf("the self-invoke policy %q is not JSON: %v", document, err)
	}
	own := "arn:aws:lambda:" + region + ":" + account + ":function:" + ref.ID
	if len(policy.Statement) != 1 {
		t.Fatalf("the self-invoke policy holds %d statements", len(policy.Statement))
	}
	got := policy.Statement[0]
	if got.Effect != "Allow" || got.Action != "lambda:InvokeFunction" ||
		!slices.Equal(got.Resource, []string{own, own + ":*"}) || got.Condition != nil {
		t.Fatalf("the statement is %+v, want lambda:InvokeFunction on %s and its versions alone", got, own)
	}
	if runtime := fake.policies["baori-runtime-"+region]; strings.Contains(runtime, "self-invoke") || runtime == "" {
		t.Fatal("the self-invoke statement replaced or joined the location's runtime policy")
	}
}

// @obligation AC-15
// TestAC15DeploySetsTheBranchRetriesOnTheVersionItPublished proves a deploy leaves the version it published, the one
// its branches are sent to, with MaximumRetryAttempts equal to split.BranchRetries, and writes nothing on the
// unqualified function.
func TestAC15DeploySetsTheBranchRetriesOnTheVersionItPublished(t *testing.T) {
	fake, _, ref := deployed(t)
	held := fake.functions[ref.ID]
	version := held.versions[len(held.versions)-1]["Version"]
	if got := held.retries[version]; got != float64(split.BranchRetries) || split.BranchRetries != 2 {
		t.Fatalf("version %s has MaximumRetryAttempts %v, want %d (all: %v)", version, got, split.BranchRetries,
			held.retries)
	}
	if _, unqualified := held.retries[""]; unqualified {
		t.Fatal("the retry setting was written on the unqualified function")
	}
}
