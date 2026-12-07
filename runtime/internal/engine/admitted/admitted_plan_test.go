package admitted_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/admitted"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// withAdmitPlan is an admission whose AdmitPlan records that it was asked, keeps the plan it saw and answers refuse.
func withAdmitPlan(asked *[]string, seen **plan.Plan, refuse error) admitted.Admission {
	a := admission(asked, "", false)
	a.AdmitPlan = func(p *plan.Plan) error {
		*asked = append(*asked, "admitPlan")
		*seen = p
		return refuse
	}
	return a
}

// @obligation AC-03
// TestAC03AdmitPlanIsAskedAfterAdmitWithThePlanOfTheRun proves AdmitPlan sees the plan the run takes, after Admit and
// before the control's start.
func TestAC03AdmitPlanIsAskedAfterAdmitWithThePlanOfTheRun(t *testing.T) {
	var asked []string
	var seen *plan.Plan
	p := &plan.Plan{Plan: plan.Version, Agent: agent, Version: "1"}
	_, data, err := withAdmitPlan(&asked, &seen, nil).Run(p, nil)
	if err != nil || data == nil || seen != p {
		t.Fatalf("an admitted plan gave %v and %s; AdmitPlan saw %v", err, data, seen)
	}
	if got := strings.Join(asked, ","); got != "control,plan,input,admit,admitPlan,start" {
		t.Errorf("asked %s", got)
	}
}

// @obligation AC-03
// TestAC03AnAdmitPlanErrorRefusesTheRun proves an AdmitPlan error refuses the run with nothing encoded and the
// control's start never asked.
func TestAC03AnAdmitPlanErrorRefusesTheRun(t *testing.T) {
	refused := errors.New("this store agent has no open licence")
	var asked []string
	var seen *plan.Plan
	_, data, err := withAdmitPlan(&asked, &seen, refused).Run(&plan.Plan{Plan: plan.Version, Agent: agent}, nil)
	if !errors.Is(err, refused) || data != nil || seen == nil {
		t.Fatalf("a refused plan gave %v and %s", err, data)
	}
	if got := strings.Join(asked, ","); got != "control,plan,input,admit,admitPlan" {
		t.Errorf("asked %s", got)
	}
}

// @obligation AC-03
// TestAC03AnUnsetAdmitPlanAdmitsEveryRun proves a nil AdmitPlan changes nothing.
func TestAC03AnUnsetAdmitPlanAdmitsEveryRun(t *testing.T) {
	var asked []string
	_, data, err := admission(&asked, "", false).Run(&plan.Plan{Plan: plan.Version, Agent: agent, Version: "1"}, nil)
	if err != nil || data == nil || strings.Join(asked, ",") != "control,plan,input,admit,start" {
		t.Errorf("an unset AdmitPlan gave %v, %s after asking %v", err, data, asked)
	}
}
