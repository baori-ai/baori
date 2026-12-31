package grant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func TestAFailureSaysWhetherTheWorkerWasGoneAndWhetherACancelCutItOff(t *testing.T) {
	own := errors.New("it broke")
	if got := grant.Failure(own, 2); got.Attempt != 2 || got.Error != "it broke" || got.CutOff || got.Unreachable {
		t.Errorf("got %+v", got)
	}
	if got := grant.Failure(wire.ErrUnreachable, 1); !got.Unreachable {
		t.Errorf("got %+v", got)
	}
	if got := grant.Failure(context.Canceled, 1); !got.CutOff {
		t.Errorf("got %+v", got)
	}
	if got := grant.Interrupted(own, context.Canceled, 1); !got.CutOff || got.Error != "it broke" {
		t.Errorf("got %+v", got)
	}
}

// signIns holds no sign-in for anyone.
type signIns struct{}

func (signIns) Held(connection, _, actor string) error {
	return errors.New(actor + " has not signed in to " + connection)
}

func TestAConnectorStepOnFakesNeedsTheSignInOfItsPerson(t *testing.T) {
	step := &plan.Step{Kind: plan.KindTool, Tool: "drive/read", Connection: "drive"}
	person := events.Actor{Kind: events.ActorUser, Name: "ann"}
	for name, one := range map[string]struct {
		step  *plan.Step
		actor events.Actor
		want  string
	}{
		"a person": {step: step, actor: person, want: "user:ann has not signed in to drive"},
		"nobody":   {step: step, actor: events.Actor{Kind: events.ActorNone}},
		"own tool": {step: &plan.Step{Kind: plan.KindTool, Tool: "lookup"}, actor: person},
	} {
		err := grant.HeldOnFakes(signIns{}, one.step, one.actor)
		got := &grant.Stated{}
		if refused := errors.As(err, &got); refused != (one.want != "") || got.Message != one.want || got.Refused != refused {
			t.Errorf("%s: got %v, want %q", name, err, one.want)
		}
	}
	if err := grant.HeldOnFakes(nil, step, person); err != nil {
		t.Errorf("a guard with no sign-ins refused: %v", err)
	}
}
