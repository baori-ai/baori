package stepplan_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func TestTheUniqueKeyIsReadFromTheContextAndTaughtOnFakes(t *testing.T) {
	step := &plan.Step{Tool: pay, Unique: []string{"input.order.id", "customer"}}
	lookup := func(path string) (any, bool) {
		return map[string]any{"input.order.id": 7, "customer": "c1"}[path], true
	}
	key, said, err := stepplan.UniqueKey(step, payPath, lookup, false)
	if err != nil || len(key) != 2 || key[0] != "input.order.id=7" ||
		said != "already done once for id 7 and customer c1" {
		t.Fatalf("key %v, said %q, err %v", key, said, err)
	}
	_, said, _ = stepplan.UniqueKey(step, payPath, lookup, true)
	if !strings.Contains(said, "allows one for each id and customer") {
		t.Fatalf("said %q", said)
	}
	missing := func(string) (any, bool) { return nil, false }
	if _, _, err := stepplan.UniqueKey(step, payPath, missing, false); err == nil {
		t.Fatal("a key the context lacks must be an error")
	}
}

func TestASameIDRetryNeedsADeclaredRecentKeyAndAttemptsLeft(t *testing.T) {
	kept := &plan.Idempotency{Supported: true, Retention: plan.Duration{Value: time.Hour, Text: "1h"}}
	step := &plan.Step{Idempotency: kept}
	if !stepplan.SameIDRetry(step, time.Minute, 1) || stepplan.SameIDRetry(step, 2*time.Hour, 1) ||
		stepplan.SameIDRetry(step, time.Minute, 2) || stepplan.SameIDRetry(&plan.Step{}, time.Minute, 1) {
		t.Fatal("a same-id retry is allowed only for a recent send with attempts left")
	}
	if stepplan.StatedInLive(false, &wire.CallError{Message: "no"}) == nil {
		t.Fatal("a stated failure on fakes stays an error")
	}
	if err := stepplan.StatedInLive(true, &wire.CallError{Message: "no"}); !errors.Is(err, wire.ErrNoAnswer) {
		t.Fatalf("a stated failure in live mode is no answer, got %v", err)
	}
	plain := errors.New("plain")
	if err := stepplan.StatedInLive(true, plain); !errors.Is(err, plain) || err.Error() != "plain" {
		t.Fatal("another error is left as it is")
	}
}
