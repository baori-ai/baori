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
// A lasting refusal is remembered and counted once like any refused document, even after the same desired state
// waited on a passing one, so observed state shows the reason it was finally refused. A passing one, such as
// policy-unknown before the person sent the policy with baori policy:send, or a refusal the seam marks Passing, such
// as a break glass hold or an approval statement not attached yet, is counted once per code and tried again on every
// sync, so the same desired state applies once the server can admit it. An error with no code is a passing failure
// tried again on the next sync.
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
	if !passing(err, refusal.Code) {
		return p.refuse(hash, ClassOf(refusal.Code), refusal.Code), false
	}
	if p.waiting[hash] != refusal.Code {
		p.wait(hash, refusal.Code)
		if p.Record != nil {
			p.Record.Refused(ClassOf(refusal.Code), refusal.Code)
		}
	}
	return refusal.Code, false
}

// lifted is a refusal a chain seam marks as one the next sync reply may lift.
type lifted interface {
	Passing() bool
}

// passing reports whether a chain refusal is tried again on the next sync: a chain.Passing code, or one its seam
// marks Passing.
func passing(err error, code string) bool {
	var mark lifted
	return chain.Passing(code) || (errors.As(err, &mark) && mark.Passing())
}

// wait remembers a desired state waiting on a passing refusal, forgetting one other when rememberWaiting are held,
// so the rest are not counted again.
func (p *Pipeline) wait(hash, code string) {
	if p.waiting == nil {
		p.waiting = map[string]string{}
	}
	for other := range p.waiting {
		if len(p.waiting) < rememberWaiting {
			break
		}
		delete(p.waiting, other)
	}
	p.waiting[hash] = code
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
