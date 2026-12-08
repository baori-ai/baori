package observe

import (
	"context"
	"regexp"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/asks"
)

// maxAskedRoles is how many approver roles one approval detail carries, as the observed-state schema allows.
const maxAskedRoles = 16

// roleCode is how an approver role is written: a lowercase code. A name with a capital or a space, or an email, does
// not match, so it is left out of an approval detail and never leaves the server (AC-16).
var roleCode = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// ApprovalLister gives Observer.Approvals over the guard's own API: GET /api/approvals read as approval details. A
// guard that does not answer gives no details; the guard's numbers already carry that failure.
func ApprovalLister(g *GuardAPI) func(ctx context.Context) []egret.ApprovalDetail {
	return g.ApprovalDetails
}

// ApprovalDetails reads the pending approvals as the agent, the plan's risk, the approver roles asked, when the answer
// is due in Unix seconds and the status. Only role codes are kept: an approver that is not one is dropped, and an
// approval whose agent or risk the guard could not read is left out, since the report names both. The newest
// MaxApprovalDetails are kept.
func (g *GuardAPI) ApprovalDetails(ctx context.Context) []egret.ApprovalDetail {
	var listed struct {
		Approvals []struct {
			Agent     string    `json:"agent"`
			Risk      string    `json:"risk"`
			Approvers []string  `json:"approvers"`
			DueAt     time.Time `json:"due_at"`
			Status    string    `json:"status"`
		} `json:"approvals"`
	}
	if err := g.get(ctx, "/api/approvals", &listed); err != nil {
		return nil
	}
	var details []egret.ApprovalDetail
	for _, approval := range listed.Approvals {
		detail := egret.ApprovalDetail{
			Agent: approval.Agent, Risk: approval.Risk, AskedRoles: rolesOnly(approval.Approvers), Status: approval.Status,
		}
		if !approval.DueAt.IsZero() {
			detail.DueAt = approval.DueAt.Unix()
		}
		if detailValid(detail) {
			details = append(details, detail)
		}
	}
	if len(details) > asks.MaxApprovalDetails {
		details = details[:asks.MaxApprovalDetails]
	}
	return details
}

// rolesOnly keeps the approvers written as role codes, once each, up to the most a detail carries.
func rolesOnly(approvers []string) []string {
	roles := []string{}
	for _, approver := range approvers {
		if roleCode.MatchString(approver) && !slices.Contains(roles, approver) && len(roles) < maxAskedRoles {
			roles = append(roles, approver)
		}
	}
	return roles
}

func detailValid(d egret.ApprovalDetail) bool {
	return roleCode.MatchString(d.Agent) && slices.Contains([]string{"low", "medium", "high"}, d.Risk) &&
		slices.Contains([]string{"pending", "approved", "declined", "expired"}, d.Status)
}
