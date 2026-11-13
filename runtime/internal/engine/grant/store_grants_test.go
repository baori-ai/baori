package grant_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	policies    = "policies"
	notes       = "notes"
	refundAgent = "refund"
)

func TestMemoryARecallNeedsReadAndARememberOrForgetNeedsWrite(t *testing.T) {
	p := &plan.Plan{Agent: refundAgent, Memory: []string{"notes:read"}}
	if err := grant.MemoryRefusal(p, &plan.Step{Memory: notes, Verb: plan.VerbRecall}); err != nil {
		t.Fatalf("a granted recall was refused: %v", err)
	}
	for _, verb := range []string{plan.VerbRemember, plan.VerbForget} {
		err := grant.MemoryRefusal(p, &plan.Step{Memory: notes, Verb: verb})
		if !errors.Is(err, grant.ErrNotGranted) || !strings.Contains(err.Error(), "Add notes:write under memory") {
			t.Fatalf("%s gave %v", verb, err)
		}
	}
}

func TestKnowledgeGuard13ASearchWithoutTheReadGrantAndAnyWriteToASetAreRefused(t *testing.T) {
	granted := &plan.Plan{Agent: refundAgent, Knowledge: []string{"policies:read"}}
	if err := grant.KnowledgeRefusal(granted, &plan.Step{Set: policies, Verb: plan.VerbSearch}); err != nil {
		t.Fatalf("a granted search was refused: %v", err)
	}
	err := grant.KnowledgeRefusal(&plan.Plan{Agent: refundAgent}, &plan.Step{Set: policies, Verb: plan.VerbSearch})
	if !errors.Is(err, grant.ErrNotGranted) || !strings.Contains(err.Error(), "Add policies:read under knowledge") {
		t.Fatalf("an ungranted search gave %v", err)
	}
	err = grant.KnowledgeRefusal(granted, &plan.Step{Set: policies, Verb: plan.VerbRemember})
	if !errors.Is(err, grant.ErrNotGranted) || !strings.Contains(err.Error(), "an agent only reads a knowledge set") {
		t.Fatalf("a write to a set gave %v", err)
	}
}
