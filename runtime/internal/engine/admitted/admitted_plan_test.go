package admitted_test

import (
	"encoding/json"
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
// last, after the control's start.
func TestAC03AdmitPlanIsAskedAfterAdmitWithThePlanOfTheRun(t *testing.T) {
	var asked []string
	var seen *plan.Plan
	p := &plan.Plan{Plan: plan.Version, Agent: agent, Version: "1"}
	_, data, err := withAdmitPlan(&asked, &seen, nil).Run(p, nil)
	if err != nil || data == nil || seen != p {
		t.Fatalf("an admitted plan gave %v and %s; AdmitPlan saw %v", err, data, seen)
	}
	if got := strings.Join(asked, ","); got != "control,plan,input,admit,start,admitPlan" {
		t.Errorf("asked %s", got)
	}
}

// @obligation AC-03
// TestAC03AnAdmitPlanErrorRefusesTheRun proves an AdmitPlan error refuses the run with nothing given back.
func TestAC03AnAdmitPlanErrorRefusesTheRun(t *testing.T) {
	refused := errors.New("this store agent has no open licence")
	var asked []string
	var seen *plan.Plan
	_, data, err := withAdmitPlan(&asked, &seen, refused).Run(&plan.Plan{Plan: plan.Version, Agent: agent}, nil)
	if !errors.Is(err, refused) || data != nil || seen == nil {
		t.Fatalf("a refused plan gave %v and %s", err, data)
	}
	if got := strings.Join(asked, ","); got != "control,plan,input,admit,start,admitPlan" {
		t.Errorf("asked %s", got)
	}
}

// @obligation AC-13
// TestAC13ARunTheControlRefusesAtStartNeverReachesAdmitPlan proves a run the control refuses at its start, or whose
// plan cannot be encoded, is refused before AdmitPlan is asked, so a count AdmitPlan keeps, such as the day's runs,
// is never spent on a run that does not start.
func TestAC13ARunTheControlRefusesAtStartNeverReachesAdmitPlan(t *testing.T) {
	var asked []string
	var seen *plan.Plan
	a := withAdmitPlan(&asked, &seen, nil)
	g := gate{start: errors.New("new runs are stopped"), asked: &asked}
	a.Gate = g
	if _, data, err := a.Run(&plan.Plan{Plan: plan.Version, Agent: agent}, nil); err == nil || data != nil {
		t.Fatalf("a run refused at start gave %v and %s", err, data)
	}
	if seen != nil || strings.Join(asked, ",") != "control,plan,input,admit,start" {
		t.Fatalf("a run refused at start asked %v and AdmitPlan saw %v", asked, seen)
	}
	asked = nil
	a.Gate = gate{asked: &asked}
	unencodable := &plan.Plan{Plan: plan.Version, Agent: agent, Input: json.RawMessage(`{`)}
	a.Input = func(json.RawMessage, any) error { return nil }
	if _, _, err := a.Run(unencodable, nil); err == nil || seen != nil {
		t.Fatalf("a plan that cannot be encoded gave %v and AdmitPlan saw %v", err, seen)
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
