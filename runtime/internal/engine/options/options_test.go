package options_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/options"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

var errRefused = errors.New("refused")

const dayCount = "day-count"

// @obligation AC-03
func TestAC03SettledKeepsThePlanWhenSettleIsUnsetOrGivesNone(t *testing.T) {
	given := &plan.Plan{}
	if got, err := (&options.Options{}).Settled(given); got != given || err != nil {
		t.Errorf("AC-03: an unset Settle gave %p, %v; want the plan given and no error", got, err)
	}
	none := &options.Options{Settle: func(*plan.Plan) (*plan.Plan, error) { return nil, nil }}
	if got, err := none.Settled(given); got != given || err != nil {
		t.Errorf("AC-03: a Settle giving no plan gave %p, %v; want the plan given and no error", got, err)
	}
}

// @obligation AC-03
func TestAC03SettledTakesThePlanSettleGivesAndRefusesOnItsError(t *testing.T) {
	given, laid := &plan.Plan{}, &plan.Plan{}
	var asked *plan.Plan
	settle := &options.Options{Settle: func(p *plan.Plan) (*plan.Plan, error) {
		asked = p
		return laid, nil
	}}
	if got, err := settle.Settled(given); got != laid || err != nil || asked != given {
		t.Errorf("AC-03: Settled gave %p, %v after asking for %p; want the settled plan", got, err, asked)
	}
	refuse := &options.Options{Settle: func(*plan.Plan) (*plan.Plan, error) { return &plan.Plan{}, errRefused }}
	if got, err := refuse.Settled(given); got != nil || !errors.Is(err, errRefused) {
		t.Errorf("AC-03: a Settle error gave %p, %v; want no plan and its error", got, err)
	}
}

// @obligation AC-03
func TestAC03SpendingIsNilWhenAdmitPlanIsUnset(t *testing.T) {
	var spent options.Spent
	if admit := (&options.Options{}).Spending(&spent); admit != nil {
		t.Error("AC-03: an unset AdmitPlan gave an admission check; want none")
	}
}

// @obligation AC-03
func TestAC03SpendingKeepsWhatAdmitPlanSpentAndItsError(t *testing.T) {
	given := &plan.Plan{}
	var asked *plan.Plan
	o := &options.Options{AdmitPlan: func(p *plan.Plan) (options.Spent, error) {
		asked = p
		return dayCount, nil
	}}
	var spent options.Spent
	if err := o.Spending(&spent)(given); err != nil || spent != dayCount || asked != given {
		t.Errorf("AC-03: Spending gave %v and kept %v after asking for %p; want the spend kept", err, spent, asked)
	}
	o.AdmitPlan = func(*plan.Plan) (options.Spent, error) { return nil, errRefused }
	spent = "stale"
	if err := o.Spending(&spent)(given); !errors.Is(err, errRefused) || spent != nil {
		t.Errorf("AC-03: a refusing AdmitPlan gave %v and kept %v; want its error and no spend", err, spent)
	}
}

// @obligation AC-03
func TestAC03UnadmittedGivesBackOnlyARealSpend(t *testing.T) {
	var back []options.Spent
	o := &options.Options{Unadmit: func(s options.Spent) { back = append(back, s) }}
	o.Unadmitted(nil)
	o.Unadmitted(dayCount)
	if len(back) != 1 || back[0] != dayCount {
		t.Errorf("AC-03: Unadmit was handed %v; want the one spend only", back)
	}
	(&options.Options{}).Unadmitted(dayCount)
}

// runs is a store that only lists runs, as WorkerStatuses reads it.
type runs struct {
	store.Store
	held []store.Run
	err  error
}

func (r runs) Runs(string) ([]store.Run, error) { return r.held, r.err }

// @obligation AC-03
func TestAC03WorkerStatusesCountsTheLiveRunsOfEachWorker(t *testing.T) {
	set := workerset.New[seams.Worker]("first", nil)
	set.Add("second", nil)
	o := &options.Options{Workers: set, Store: runs{held: []store.Run{
		{Status: "running", Worker: 0}, {Status: "done", Worker: 0}, {Status: "waiting", Worker: 1},
	}}}
	got, err := o.WorkerStatuses(func(status string) bool { return status == "done" })
	if err != nil || len(got) != 2 || got[0].LiveRuns != 1 || got[1].LiveRuns != 1 || !got[1].Current {
		t.Errorf("AC-03: WorkerStatuses gave %+v, %v; want one live run on each worker", got, err)
	}
}

// @obligation AC-03
func TestAC03WorkerStatusesSaysWhenTheRunsCannotBeListed(t *testing.T) {
	o := &options.Options{Workers: workerset.New[seams.Worker]("", nil), Store: runs{err: errRefused}}
	if got, err := o.WorkerStatuses(func(string) bool { return false }); got != nil || !errors.Is(err, errRefused) {
		t.Errorf("AC-03: a store that cannot list gave %+v, %v; want its error", got, err)
	}
}
