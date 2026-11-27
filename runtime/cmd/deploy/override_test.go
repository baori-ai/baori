package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// @obligation AC-6 EF-04
// TestAC6EF04ATestPinOverrideIsLoud proves a deploy run with the test-only pin or key file prints one stderr line
// naming the override and sets override in its JSON line, on success and on refusal, and a run with neither set says
// nothing of an override.
func TestAC6EF04ATestPinOverrideIsLoud(t *testing.T) {
	b := newBench(t)
	result, logs := overrideRun(t, b, b.args(policyFlag, drivertest.Digest(50)))
	if !result.OK || !result.Override || strings.Count(logs, overrideLine) != 1 {
		t.Fatalf("an overridden deploy gave %+v and %q, want override and one stderr line", result, logs)
	}
	delete(b.env, PinFileKey)
	result, logs = overrideRun(t, b, b.args())
	if result.OK || !result.Override || strings.Count(logs, overrideLine) != 1 {
		t.Fatalf("a deploy with only the key file gave %+v and %q, want override on the refusal too", result, logs)
	}
	delete(b.env, PinKeyFileKey)
	result, logs = overrideRun(t, b, b.args())
	if result.Override || strings.Contains(logs, "override") {
		t.Fatalf("a deploy with no override gave %+v and %q, want no override", result, logs)
	}
}

func overrideRun(t *testing.T, b *bench, args []string) (Result, string) {
	t.Helper()
	var out, logs bytes.Buffer
	run(context.Background(), args, &out, &logs, b.deps)
	var result Result
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("the output %q is not one JSON line: %v", out.String(), err)
	}
	return result, logs.String()
}
