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
