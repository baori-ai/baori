package asks

import (
	"encoding/json"
	"strings"
	"testing"
)

// @obligation AC-38
// TestAC38EachAsksBlockChecksItsOwnShape proves the shapes package egret aliases: a whole report passes, each block
// out of shape fails.
func TestAC38EachAsksBlockChecksItsOwnShape(t *testing.T) {
	good := Report{
		RefusedReleases: []RefusedRelease{{
			Release: "sha256:" + strings.Repeat("a", 64), Environment: "staging",
			Code: "location-role-missing", At: 1,
		}},
		Approvals: []ApprovalDetail{{
			Agent: "refunds", Risk: "high", AskedRoles: []string{"finance-lead"},
			Status: "pending",
		}},
		AuditConfirmation: &AuditConfirmation{
			ContractVersion: AuditBatchVersion,
			Company:         "01m89htrxp29v1q0swgp814fr5", Refused: "audit-company",
		},
		AsleepAt: 1, SettingsSchemaVersion: 1,
	}
	if !good.Shaped() {
		t.Fatal("a whole report is out of shape")
	}
	bad := map[string]func(r *Report){
		"a release not a digest": func(r *Report) { r.RefusedReleases[0].Release = "latest" },
		"a repeated role":        func(r *Report) { r.Approvals[0].AskedRoles = []string{"a", "a"} },
		"an unknown refusal":     func(r *Report) { r.AuditConfirmation.Refused = "audit-other" },
		"a time past JSON":       func(r *Report) { r.AsleepAt = MaxTime + 1 },
		"an unsigned head":       func(r *Report) { r.AuditConfirmation.Refused, r.AuditConfirmation.LastSequence = "", 1 },
	}
	for name, change := range bad {
		r := good
		r.RefusedReleases = append([]RefusedRelease(nil), good.RefusedReleases...)
		r.Approvals = append([]ApprovalDetail(nil), good.Approvals...)
		confirmation := *good.AuditConfirmation
		r.AuditConfirmation = &confirmation
		change(&r)
		if r.Shaped() {
			t.Errorf("%s passed", name)
		}
	}
}

// @obligation AC-38
// TestAC38AskedRolesIsAListAndAnAuditBatchIsBounded proves asked_roles is written as a list and an audit batch is
// bounded to MaxAuditEvents events.
func TestAC38AskedRolesIsAListAndAnAuditBatchIsBounded(t *testing.T) {
	raw, _ := json.Marshal(ApprovalDetail{})
	events := `{"events":[` + strings.TrimSuffix(strings.Repeat(`{},`, MaxAuditEvents+1), ",") + `]}`
	if !strings.Contains(string(raw), `"asked_roles":[]`) || !Bounded(nil) || Bounded([]byte(events)) ||
		Bounded([]byte(`[]`)) {
		t.Fatalf("asked_roles %s, or the batch bound, is wrong", raw)
	}
}

// @obligation AC-38
// TestAC38AnApprovalOrConfirmationOffItsShapeIsRefused proves each approval and audit confirmation check on its own:
// a bad agent, risk, status, due time or role list fails; no confirmation passes, a whole signed one passes, and one
// with another contract version or company, or a refusal beside a sequence, fails.
func TestAC38AnApprovalOrConfirmationOffItsShapeIsRefused(t *testing.T) {
	approval := ApprovalDetail{Agent: "refunds", Risk: "low", AskedRoles: []string{"finance-lead"}, Status: "expired"}
	if !approval.Valid() {
		t.Fatal("a whole approval is refused")
	}
	for name, change := range map[string]func(a *ApprovalDetail){
		"an agent not a code":  func(a *ApprovalDetail) { a.Agent = "Refunds Desk" },
		"an unknown risk":      func(a *ApprovalDetail) { a.Risk = "severe" },
		"an unknown status":    func(a *ApprovalDetail) { a.Status = "open" },
		"a due time past JSON": func(a *ApprovalDetail) { a.DueAt = MaxTime + 1 },
		"too many roles":       func(a *ApprovalDetail) { a.AskedRoles = make([]string, maxAskedRoles+1) },
		"a person as a role":   func(a *ApprovalDetail) { a.AskedRoles = []string{"ann@example.com"} },
	} {
		a := approval
		change(&a)
		if a.Valid() {
			t.Errorf("%s passed", name)
		}
	}
	signed := AuditConfirmation{
		ContractVersion: AuditBatchVersion, Company: "01M89HTRXP29V1Q0SWGP814FR5", LastSequence: 7,
		LastHash: strings.Repeat("e", 64), Signature: "c2lnbmVk",
	}
	if !(*AuditConfirmation)(nil).Valid() || !signed.Valid() {
		t.Fatal("no confirmation, or a whole signed one, is refused")
	}
	for name, change := range map[string]func(c *AuditConfirmation){
		"another contract version": func(c *AuditConfirmation) { c.ContractVersion = "egret.audit.batch.v2" },
		"a company not a ULID":     func(c *AuditConfirmation) { c.Company = "acme" },
		"a refusal with a head":    func(c *AuditConfirmation) { c.Refused = "audit-sequence-gap" },
		"a hash not hex":           func(c *AuditConfirmation) { c.LastHash = "latest" },
		"a padded signature":       func(c *AuditConfirmation) { c.Signature = "c2lnbmVk=" },
	} {
		c := signed
		change(&c)
		if c.Valid() {
			t.Errorf("%s passed", name)
		}
	}
}
