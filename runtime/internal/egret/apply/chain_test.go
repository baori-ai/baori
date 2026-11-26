package apply

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// How the order of calls names the release gate and the executor.
const (
	gateCall     = "gate"
	executorCall = "executor"
)

// calls is the order the chain seams and the executor ran in.
type calls struct{ ran []string }

type policyCheck struct {
	calls *calls
	err   error
}

func (p *policyCheck) Check(_ context.Context, desired egret.DesiredState) error {
	p.calls.ran = append(p.calls.ran, "policy:"+desired.Environment)
	return p.err
}

type releaseGate struct {
	calls    *calls
	err      error
	release  []byte
	approval []byte
}

func (g *releaseGate) Admit(_ context.Context, _ egret.DesiredState, release, approval []byte) error {
	g.calls.ran = append(g.calls.ran, gateCall)
	g.release, g.approval = release, approval
	return g.err
}

func chainFixture(t *testing.T, policyErr, gateErr error) (*fixture, *calls, *releaseGate) {
	t.Helper()
	f := newFixture(t)
	order := &calls{}
	gate := &releaseGate{calls: order, err: gateErr}
	f.pipeline.PolicyCheck = &policyCheck{calls: order, err: policyErr}
	f.pipeline.ReleaseGate = gate
	return f, order, gate
}

// gateCase is one run of the chain seams: what each seam answers, the calls that ran, the code reached and the
// refusals counted.
type gateCase struct {
	name    string
	policy  error
	gate    error
	ran     []string
	code    string
	counted []string
}

func gateCases() []gateCase {
	policyRan := "policy:" + env
	return []gateCase{
		{"both admit", nil, nil, []string{policyRan, gateCall, executorCall}, CodeApplied, nil},
		{
			"the policy check refuses", chain.Refuse("policy-sequence-mismatch"), nil,
			[]string{policyRan},
			"policy-sequence-mismatch",
			[]string{"policy:policy-sequence-mismatch"},
		},
		{
			"the gate refuses a release", nil, chain.Refuse("release-outside-policy"),
			[]string{policyRan, gateCall},
			"release-outside-policy",
			[]string{"release:release-outside-policy"},
		},
		{
			"the gate refuses an approval", nil, chain.Refuse("production-two-person"),
			[]string{policyRan, gateCall},
			"production-two-person",
			[]string{"approval:production-two-person"},
		},
	}
}

// @obligation AC-36
// TestRefusingPolicyCheckStopsBeforeTheGateAndTheExecutor proves the pipeline runs PolicyCheck, then ReleaseGate, then
// the executor, that a refusing PolicyCheck stops before the gate and the executor, that a refusing gate stops before
// the executor, and that each refusal is counted under its class with nothing saved.
func TestRefusingPolicyCheckStopsBeforeTheGateAndTheExecutor(t *testing.T) {
	for _, c := range gateCases() {
		t.Run(c.name, func(t *testing.T) {
			f, order, _ := chainFixture(t, c.policy, c.gate)
			code := f.apply(egret.Reply{Desired: f.desired(f.doc, 1, egret.ActionHealth)})
			ran := append(slices.Clone(order.ran), f.exec.names()...)
			if code != c.code || !slices.Equal(ran, c.ran) || !slices.Equal(f.record.refusals, c.counted) {
				t.Fatalf("got %s after %v counting %v, want %s after %v counting %v", code, ran, f.record.refusals,
					c.code, c.ran, c.counted)
			}
			if c.code != CodeApplied && f.store.saves != 0 {
				t.Fatalf("got %d saves after a refusal, want none", f.store.saves)
			}
		})
	}
}

// names lists the executor's runs as the order of calls names them.
func (e *executor) names() []string {
	names := make([]string, 0, len(e.ran))
	for range e.ran {
		names = append(names, executorCall)
	}
	return names
}

// @obligation AC-36
// TestLastingChainRefusalIsCountedOnce proves a desired state the gate refused for good is remembered: the same
// document again is refused before and runs no seam.
func TestLastingChainRefusalIsCountedOnce(t *testing.T) {
	f, order, _ := chainFixture(t, nil, chain.Refuse("release-wrong-environment"))
	reply := egret.Reply{Desired: f.desired(f.doc, 1, egret.ActionHealth)}
	f.steps([]step{
		{"the first refusal", reply, "release-wrong-environment"},
		{"the same document", reply, CodeSeen},
	})
	if len(order.ran) != 2 || len(f.record.refusals) != 1 {
		t.Fatalf("got seams %v and refusals %v, want one run and one count", order.ran, f.record.refusals)
	}
}

// @obligation AC-36
// TestPolicyUnknownAppliesOnceThePolicyArrives proves a desired state refused with policy-unknown is counted once,
// not stored, tried again on every sync, and applies with no other step once the policy check admits it.
func TestPolicyUnknownAppliesOnceThePolicyArrives(t *testing.T) {
	f, _, _ := chainFixture(t, chain.Refuse(chain.CodePolicyUnknown), nil)
	reply := egret.Reply{Desired: f.desired(f.doc, 1, egret.ActionHealth)}
	f.steps([]step{
		{"the policy not sent yet", reply, chain.CodePolicyUnknown},
		{"the next sync", reply, chain.CodePolicyUnknown},
	})
	if len(f.record.refusals) != 1 || f.store.saves != 0 || len(f.exec.ran) != 0 {
		t.Fatalf("got refusals %v, %d saves and %d runs, want one count and nothing stored or run",
			f.record.refusals, f.store.saves, len(f.exec.ran))
	}
	f.pipeline.PolicyCheck = &policyCheck{calls: &calls{}}
	f.steps([]step{{"after baori policy:send", reply, CodeApplied}})
}

// @obligation AC-36
// TestGateHandsOnTheReplyBundles proves the release gate gets the exact release and approval bundle bytes of the
// reply, and that a seam error with no code is tried again on the next sync without being counted.
func TestGateHandsOnTheReplyBundles(t *testing.T) {
	f, _, gate := chainFixture(t, nil, errors.New("state volume busy"))
	reply := egret.Reply{
		Desired: f.desired(f.doc, 1, egret.ActionHealth), ReleaseBundle: []byte("release"),
		ApprovalBundle: []byte("approval"),
	}
	if code := f.apply(reply); code != CodeRetry || len(f.record.refusals) != 0 {
		t.Fatalf("got %s with refusals %v, want %s and none counted", code, f.record.refusals, CodeRetry)
	}
	if string(gate.release) != "release" || string(gate.approval) != "approval" {
		t.Fatalf("got bundles %q and %q, want the reply's", gate.release, gate.approval)
	}
}

// TestWaitingMemoryIsBounded proves the memory of desired states waiting on a passing refusal holds at most its bound
// and forgets one at a time, so the states it still holds are not counted again.
func TestWaitingMemoryIsBounded(t *testing.T) {
	f, _, _ := chainFixture(t, chain.Refuse(chain.CodePolicyUnknown), nil)
	var last egret.Reply
	for seq := int64(1); seq <= rememberWaiting+1; seq++ {
		last = egret.Reply{Desired: f.desired(f.doc, seq, egret.ActionHealth)}
		f.apply(last)
	}
	f.apply(last)
	if len(f.pipeline.waiting) != rememberWaiting || len(f.record.refusals) != rememberWaiting+1 {
		t.Fatalf("got %d remembered and %d counted, want %d and %d", len(f.pipeline.waiting),
			len(f.record.refusals), rememberWaiting, rememberWaiting+1)
	}
}

// TestClassOfChainCodes proves each chain code family is counted under its observed-state class.
func TestClassOfChainCodes(t *testing.T) {
	cases := map[string]string{
		"policy-unknown": ClassPolicy, "release-road": ClassRelease, "builder-busy": ClassRelease,
		"approval-expired": ClassApproval, "production-two-person": ClassApproval,
		"document-shape": ClassDocument, "document-replay": ClassReplay, "wrong-key": ClassSignature,
	}
	for code, want := range cases {
		if got := ClassOf(code); got != want {
			t.Errorf("got %s for %s, want %s", got, code, want)
		}
	}
}
