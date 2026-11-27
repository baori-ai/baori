package apply

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// chainCheck runs the chain seams on a verified desired state before the executor: PolicyCheck, then ReleaseGate with
// the upload's release and approval bundles. A nil seam is skipped. It gives the first refusal, or nil when both
// admit.
func (p *Pipeline) chainCheck(ctx context.Context, desired egret.DesiredState, release, approval []byte) error {
	if p.PolicyCheck != nil {
		if err := p.PolicyCheck.Check(ctx, desired); err != nil {
			return err
		}
	}
	if p.ReleaseGate == nil {
		return nil
	}
	return p.ReleaseGate.Admit(ctx, desired, release, approval)
}
