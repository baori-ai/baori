package settings

import (
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// codePlan is the refund agent's plan as its code states it: 5 cents a run, one approver by email, two hosts.
func codePlan() *plan.Plan {
	return &plan.Plan{
		Plan: plan.Version, Agent: agentRefund, Version: "1.0.0",
		Budget: &plan.Budget{Run: &plan.Envelope{Money: &plan.Money{Amount: 0.05, Currency: euro}}},
		Steps: []plan.Step{
			{ID: "fetch", Kind: plan.KindTool, Tool: "orders.read", Hosts: []string{"api.shopify.com", "api.other.com"}},
			{
				ID: "approve", Kind: plan.KindApproval, Approval: stepRefund, Approvers: []string{"approver"},
				Count: 1, Via: map[string]any{"email": true},
			},
		},
	}
}

// version is an applied version of the refund agent in production holding the given values.
func version(t *testing.T, sequence int64, values ...map[string]any) Applied {
	t.Helper()
	payload := exampleDoc(t, func(d map[string]any) {
		list := make([]any, 0, len(values))
		for _, one := range values {
			list = append(list, one)
		}
		d["values"], d["sequence"] = list, sequence
	})
	return Applied{
		Agent: agentRefund, Environment: "production", Sequence: sequence, Digest: DigestOf(payload), Payload: payload,
	}
}

func budget(minor int) map[string]any {
	return map[string]any{
		fieldKey: KeyBudgetRun, fieldType: typeMoney, fieldValue: map[string]any{"amount_minor": minor, "currency": euro},
	}
}

func needed(count int) map[string]any {
	return map[string]any{fieldKey: KeyApprovalCount, fieldTarget: stepRefund, fieldType: typeInteger, fieldValue: count}
}

func snapshot(t *testing.T, p *plan.Plan) string {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// settled settles the code plan and gives the run budget and approvers needed it takes.
func settled(t *testing.T, overlay *Overlay, p *plan.Plan) (float64, int) {
	t.Helper()
	got, err := overlay.Settle(p)
	if err != nil || got == nil {
		t.Errorf("got %v %v, want a settled plan", got, err)
		return 0, 0
	}
	return got.Budget.Run.Money.Amount, got.Steps[1].Count
}

// @obligation AC-13
// New runs take a newly applied version and a running run keeps its settings; Settle gives a copy and never changes
// the plan; a run starting while versions apply takes the whole old or the whole new settings (go test -race).
func TestAC13NewRunsTakeTheNewVersionAndARunningRunKeepsItsOwn(t *testing.T) {
	store := &Store{}
	overlay := NewOverlay("production", store)
	p := codePlan()
	before := snapshot(t, p)
	kept, err := overlay.Settle(p)
	failIf(t, kept != nil || err != nil, "got %v %v, want the plan kept while nothing is applied", kept, err)
	old, next := version(t, 1, budget(500), needed(2)), version(t, 2, budget(800), needed(3))
	must(t, store.Put(old))
	running, err := overlay.Settle(p)
	must(t, err)
	failIf(t, running.Budget.Run.Money.Amount != 5 || running.Steps[1].Count != 2, "got %+v, want 5 EUR and 2", running)
	must(t, store.Put(next))
	amount, count := settled(t, overlay, p)
	failIf(t, amount != 8 || count != 3, "got %v and %d, want the new run at 8 EUR and 3 approvers", amount, count)
	failIf(t, running.Budget.Run.Money.Amount != 5 || running.Steps[1].Count != 2 || snapshot(t, p) != before,
		"a running run or the code plan changed when a version applied")
	other, _ := NewOverlay("staging", store).Settle(p)
	failIf(t, other != nil, "a production version reached a staging run")
	racing(t, store, overlay, p, old, next)
	failIf(t, snapshot(t, p) != before, "Settle changed the plan it was given")
}

// racing flips the store between two versions while runs start, all released at one barrier, and fails a run that
// took a mix of the two.
func racing(t *testing.T, store *Store, overlay *Overlay, p *plan.Plan, old, next Applied) {
	t.Helper()
	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Add(1)
	go func() {
		defer wait.Done()
		<-start
		for i := range 50 {
			_ = store.Put([]Applied{old, next}[i%2])
		}
	}()
	for range 8 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			for range 25 {
				amount, count := settled(t, overlay, p)
				if (amount != 5 || count != 2) && (amount != 8 || count != 3) {
					t.Errorf("got %v and %d, a mix of two versions", amount, count)
				}
			}
		}()
	}
	close(start)
	wait.Wait()
}

// @obligation AC-17
// A setting the newer version leaves out reads as the code's starting value: the budget and a host switched off come
// back as the code states them, and pause back off lets runs start again.
func TestAC17ASettingLeftOutReadsAsTheCodeStartingValue(t *testing.T) {
	store := &Store{}
	overlay := NewOverlay("production", store)
	p := codePlan()
	hostOff := map[string]any{fieldKey: KeyHostOn, fieldTarget: "api.other.com", fieldType: typeSwitch, fieldValue: false}
	channel := map[string]any{
		fieldKey: KeyApprovalChan, fieldTarget: stepRefund, fieldType: "channel", fieldValue: "slack",
	}
	roles := map[string]any{
		fieldKey: KeyApprovalRoles, fieldTarget: stepRefund, fieldType: typeRoles, fieldValue: []string{"finance-lead"},
	}
	must(t, store.Put(version(t, 1, budget(800), hostOff, channel, roles)))
	first, err := overlay.Settle(p)
	must(t, err)
	failIf(t, first.Budget.Run.Money.Amount != 8 || !reflect.DeepEqual(first.Steps[0].Hosts,
		[]string{"api.shopify.com"}) || !reflect.DeepEqual(first.Steps[1].Via, map[string]any{"slack": true}) ||
		!reflect.DeepEqual(first.Steps[1].Approvers, []string{"finance-lead"}),
		"got %+v, want the first version laid over the plan", first)
	paused := map[string]any{fieldKey: KeyPause, fieldType: typeSwitch, fieldValue: true}
	must(t, store.Put(version(t, 2, paused)))
	_, err = overlay.Settle(p)
	failIf(t, !errors.Is(err, ErrPaused), "got %v, want a paused agent to refuse new runs", err)
	must(t, store.Put(version(t, 3)))
	back, err := overlay.Settle(p)
	must(t, err)
	failIf(t, snapshot(t, back) != snapshot(t, p), "got %+v, want every left-out setting back at its starting value", back)
	other := map[string]any{
		fieldKey: KeyBudgetRun, fieldType: typeMoney, fieldValue: map[string]any{"amount_minor": 900, "currency": "GBP"},
	}
	must(t, store.Put(version(t, 4, other)))
	kept, err := overlay.Settle(p)
	must(t, err)
	failIf(t, kept.Budget.Run.Money.Currency != euro || kept.Budget.Run.Money.Amount != 0.05,
		"got %+v, want a budget in another currency left as the code set it", kept.Budget.Run.Money)
}
