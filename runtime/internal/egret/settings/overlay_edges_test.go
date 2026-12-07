package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// nestedPlan is a plan with no budget whose approval steps sit inside a group and behind an orUse.
func nestedPlan() *plan.Plan {
	approve := func(id string, via map[string]any) plan.Step {
		return plan.Step{ID: id, Kind: plan.KindApproval, Approval: stepRefund, Count: 1, Via: via}
	}
	fallback := approve("fallback", map[string]any{viaEmail: false})
	return &plan.Plan{
		Plan: plan.Version, Agent: agentRefund, Version: "1.0.0",
		Steps: []plan.Step{{
			ID: "group", Kind: plan.KindTool, Tool: "orders.read", OrUse: &fallback,
			Steps: []plan.Step{approve("inner", map[string]any{viaEmail: map[string]any{"to": "role:finance-lead"}})},
		}},
	}
}

// @obligation AC-13
// TestAC13ApprovalValuesReachNestedStepsAndAMonthBudgetIsAddedToAPlanWithNone proves the overlay reaches an approval
// step inside a group and behind an orUse, keeps the settings a channel already holds, adds a month budget to a plan
// with no budget, and leaves a value that does not read as the code set it.
func TestAC13ApprovalValuesReachNestedStepsAndAMonthBudgetIsAddedToAPlanWithNone(t *testing.T) {
	store := &Store{}
	month := map[string]any{
		fieldKey: KeyBudgetMonth, fieldType: typeMoney, fieldValue: contract.Money{AmountMinor: 2500, Currency: euro},
	}
	channel := map[string]any{
		fieldKey: KeyApprovalChan, fieldTarget: stepRefund, fieldType: "channel", fieldValue: viaEmail,
	}
	must(t, store.Put(version(t, 1, month, needed(3), channel)))
	got, err := NewOverlay(envProd, store).Settle(nestedPlan())
	must(t, err)
	inner, fallback := got.Steps[0].Steps[0], got.Steps[0].OrUse
	failIf(t, got.Budget == nil || got.Budget.Month.Money.Amount != 25 || got.Budget.Run != nil,
		"got %+v, want a month budget of 25 EUR and no run budget", got.Budget)
	failIf(t, inner.Count != 3 || fallback.Count != 3, "got %d and %d, want 3 approvers on both", inner.Count,
		fallback.Count)
	failIf(t, !reflect.DeepEqual(inner.Via, map[string]any{viaEmail: map[string]any{"to": "role:finance-lead"}}),
		"got %v, want the email settings kept", inner.Via)
	failIf(t, !reflect.DeepEqual(fallback.Via, map[string]any{viaEmail: true}), "got %v, want email on", fallback.Via)
	unread := nestedPlan()
	for key, value := range map[string]string{
		KeyApprovalCount: `"three"`, KeyApprovalRoles: `"approver"`, KeyApprovalChan: `7`, KeyBudgetMonth: `"lots"`,
	} {
		target := stepRefund
		must(t, lay(unread, contract.SettingValue{Key: contract.SettingKey(key), Value: []byte(value), Target: &target}))
	}
	failIf(t, unread.Budget == nil || unread.Budget.Month != nil ||
		snapshotSteps(t, unread) != snapshotSteps(t, nestedPlan()),
		"got %+v, want values that do not read to change nothing", unread)
}

// snapshotSteps is the JSON of a plan's steps.
func snapshotSteps(t *testing.T, p *plan.Plan) string {
	t.Helper()
	return snapshot(t, &plan.Plan{Steps: p.Steps})
}

// @obligation AC-13
// TestAC13AStoreOrVersionOrPlanThatDoesNotReadRefusesTheRun proves a store that does not read, an applied version that
// does not read and a plan that cannot be copied each refuse the run, and no overlay or no plan keeps the plan.
func TestAC13AStoreOrVersionOrPlanThatDoesNotReadRefusesTheRun(t *testing.T) {
	broken := t.TempDir()
	must(t, os.WriteFile(filepath.Join(broken, AppliedFile), []byte("not json"), 0o600))
	_, err := NewOverlay(envProd, &Store{Dir: broken}).Settle(codePlan())
	failIf(t, err == nil || !strings.Contains(err.Error(), "cannot be read"), "got %v, want a store error", err)
	store := &Store{}
	must(t, store.Put(Applied{Agent: agentRefund, Environment: envProd, Payload: []byte("{")}))
	overlay := NewOverlay(envProd, store)
	_, err = overlay.Settle(codePlan())
	failIf(t, err == nil || !strings.Contains(err.Error(), "does not read"), "got %v, want a version error", err)
	must(t, store.Put(version(t, 1, budget(500))))
	uncopyable := codePlan()
	uncopyable.Steps[1].Via = map[string]any{viaEmail: make(chan int)}
	got, err := overlay.Settle(uncopyable)
	failIf(t, err == nil || got != nil, "got %v %v, want a plan that cannot be copied refused", got, err)
	for _, o := range []*Overlay{nil, {Environment: envProd}} {
		got, err := o.Settle(codePlan())
		failIf(t, got != nil || err != nil, "got %v %v, want the plan kept with no overlay", got, err)
	}
	got, err = overlay.Settle(nil)
	failIf(t, got != nil || err != nil, "got %v %v, want no plan kept", got, err)
}
