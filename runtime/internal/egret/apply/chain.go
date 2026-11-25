package apply

import (
	"context"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// rememberWaiting bounds how many desired states waiting on a passing chain refusal are remembered, so each is counted
// once while it is tried on every sync.
const rememberWaiting = 64

// gate runs the chain seams on a verified desired state before the executor: PolicyCheck, then ReleaseGate with the
// reply's release and approval bundles. A nil seam is skipped. It gives the refusal code, or nothing when both admit.
// A lasting refusal is remembered and counted once like any refused document. A passing one, such as policy-unknown
// before the person sent the policy with baori policy:send, is counted once and tried again on every sync, so the
// same desired state applies once the server can admit it. An error with no code is a passing failure tried again on
// the next sync.
func (p *Pipeline) gate(ctx context.Context, desired egret.DesiredState, reply egret.Reply) (string, bool) {
	err := p.chainCheck(ctx, desired, reply)
	if err == nil {
		return "", true
	}
	var refusal egret.Refusal
	if !errors.As(err, &refusal) {
		return CodeRetry, false
	}
	hash := hashOf(reply.Desired)
	if !chain.Passing(refusal.Code) {
		return p.refuse(hash, ClassOf(refusal.Code), refusal.Code), false
	}
	if p.waiting[hash] != refusal.Code {
		if p.waiting == nil || len(p.waiting) >= rememberWaiting {
			p.waiting = map[string]string{}
		}
		p.waiting[hash] = refusal.Code
		if p.Record != nil {
			p.Record.Refused(ClassOf(refusal.Code), refusal.Code)
		}
	}
	return refusal.Code, false
}

func (p *Pipeline) chainCheck(ctx context.Context, desired egret.DesiredState, reply egret.Reply) error {
	if p.PolicyCheck != nil {
		if err := p.PolicyCheck.Check(ctx, desired); err != nil {
			return err
		}
	}
	if p.ReleaseGate == nil {
		return nil
	}
	return p.ReleaseGate.Admit(ctx, desired, reply.ReleaseBundle, reply.ApprovalBundle)
}
