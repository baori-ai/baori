package admitted_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/admitted"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// agent is the agent every test plan names.
const agent = "refund"

// gate is the control in force in a test: what it answers at once and at start, and whether start was asked.
type gate struct {
	atOnce, start error
	queued        bool
	asked         *[]string
}

func (g gate) AtOnce() error {
	*g.asked = append(*g.asked, "control")
	return g.atOnce
}

func (g gate) Start() (bool, error) {
	*g.asked = append(*g.asked, "start")
	return g.queued, g.start
}

// admission is an admission whose every check records that it was asked and answers what refuse names for it.
func admission(asked *[]string, refuse string, queued bool) admitted.Admission {
	answer := func(name string) error {
		*asked = append(*asked, name)
		if name == refuse {
			return errors.New(name + " refused")
		}
		return nil
	}
	g := gate{queued: queued, asked: asked}
	switch refuse {
	case "control":
		g.atOnce = errors.New("control refused")
	case "start":
		g.start = errors.New("start refused")
	}
	return admitted.Admission{
		Gate:  g,
		Check: func(*plan.Plan) error { return answer("plan") },
		Input: func(json.RawMessage, any) error { return answer("input") },
		Admit: func() error { return answer("admit") },
	}
}

func TestEachAdmissionCheckRefusesInOrderAndStopsTheChecksAfterIt(t *testing.T) {
	order := []string{"control", "plan", "input", "admit", "start"}
	for at, refuse := range order {
		var asked []string
		_, data, err := admission(&asked, refuse, false).Run(&plan.Plan{Agent: agent}, nil)
		if err == nil || err.Error() != refuse+" refused" || data != nil {
			t.Errorf("refusing at %s gave %v and %s", refuse, err, data)
		}
		if strings.Join(asked, ",") != strings.Join(order[:at+1], ",") {
			t.Errorf("refusing at %s asked %v, want %v", refuse, asked, order[:at+1])
		}
	}
}

func TestAnAdmittedRunGivesWhetherItQueuesAndItsPlanEncoded(t *testing.T) {
	var asked []string
	p := &plan.Plan{Plan: plan.Version, Agent: agent, Version: "1"}
	queued, data, err := admission(&asked, "", true).Run(p, map[string]any{"order": 7})
	var back plan.Plan
	if err != nil || !queued || json.Unmarshal(data, &back) != nil || back.Agent != agent {
		t.Fatalf("an admitted run gave %v, %s, %v", queued, data, err)
	}
	open := admission(&asked, "", false)
	open.Admit = nil
	if queued, _, err := open.Run(p, nil); err != nil || queued {
		t.Errorf("a run with no admit hook gave %v, %v, want started at once", queued, err)
	}
}

func TestAPlanThatCannotBeEncodedIsRefusedNamingItsAgent(t *testing.T) {
	var asked []string
	p := &plan.Plan{Agent: agent, Metadata: json.RawMessage(`{"cut off"`)}
	if _, data, err := admission(&asked, "", false).Run(p, nil); err == nil ||
		!strings.Contains(err.Error(), agent) || data != nil {
		t.Errorf("a plan with broken metadata gave %v and %s, want a refusal naming the agent", err, data)
	}
}
