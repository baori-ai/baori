package plan_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	bindsHead  = `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[`
	bindingAsk = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund"}`
	refundLine = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"}`
	subHead    = `{"id":"sub","kind":"agent","agent":"sub","plan":{"plan":1,"agent":"sub","version":"1.0.0","steps":[`
	subTail    = `]}}`
)

func loadSteps(steps ...string) error {
	_, err := plan.Decode(strings.NewReader(bindsHead + strings.Join(steps, ",") + `]}`))
	return err
}

func TestAC6AnApprovalWhoseBoundWriteSharesItsIDWithASubAgentWriteIsRefusedAtLoad(t *testing.T) {
	err := loadSteps(subHead+refundLine+subTail, bindingAsk, refundLine)
	if !errors.Is(err, plan.ErrBinds) || !strings.Contains(err.Error(), "approval large binds \"refund\"") {
		t.Errorf("got %v, want the approval refused with a sentence naming it", err)
	}
}

func TestTD01M6JPV7PPEveryApprovalBindsExactlyOneWriteInItsReach(t *testing.T) {
	nested := `{"id":"both","kind":"parallel","steps":[{"id":"flow","kind":"sequence","steps":[` + refundLine + `]}]}`
	fallback := `{"id":"read","kind":"tool","tool":"t","access":"read","orUse":` + refundLine + `}`
	cases := []struct {
		name  string
		steps []string
		ok    bool
	}{
		{"a write nested in a group beside another", []string{bindingAsk, nested, refundLine}, false},
		{"a write in a fallback beside another", []string{bindingAsk, fallback, refundLine}, false},
		{"binds that names no write", []string{bindingAsk}, false},
		{"binds that names a step that is no write", []string{bindingAsk, `{"id":"refund","kind":"code"}`}, false},
		{"a write only in a sub-agent", []string{bindingAsk, subHead + refundLine + subTail}, false},
		{"one write", []string{bindingAsk, refundLine}, true},
		{"one nested write", []string{bindingAsk, nested}, true},
		{"a sub-agent's own write", []string{subHead + bindingAsk + "," + refundLine + subTail, refundLine}, true},
		{"an approval with no binds", []string{strings.Replace(bindingAsk, `,"binds":"refund"`, "", 1)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := loadSteps(tc.steps...)
			if tc.ok != (err == nil) || err != nil && !errors.Is(err, plan.ErrBinds) {
				t.Errorf("got %v, want loaded %v", err, tc.ok)
			}
		})
	}
}
