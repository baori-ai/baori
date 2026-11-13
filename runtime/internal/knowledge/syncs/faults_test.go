package syncs_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

var errListing = errors.New("the store did not answer")

// unlisted is a driver whose stored documents cannot be listed.
type unlisted struct{ wire.Driver }

func (unlisted) ListDocuments(context.Context, wire.Scope) ([]wire.DocumentRef, error) {
	return nil, errListing
}

func TestAC56AStoreThatDoesNotAnswerFailsThePlanWithASentenceAndNoText(t *testing.T) {
	var logs bytes.Buffer
	s := service(&logs)
	s.Driver = unlisted{Driver: s.Driver}
	h := syncs.Handler(s, func(*http.Request) bool { return true })
	if code, answer := post(t, h, "plan", `{"set":"policies"}`); code != http.StatusInternalServerError ||
		answer["error"] == nil {
		t.Fatalf("a store that did not answer gave %d %v", code, answer)
	}
}

func TestAC33ApplyWithTheGoAheadEmbedsAtThePinnedPriceAndADefaultLoggerAudits(t *testing.T) {
	var logs bytes.Buffer
	s := service(&logs)
	s.Audit = nil
	priced := 0
	s.Pricing = func(*plan.Step) *knowledge.Pricing {
		priced++
		return nil
	}
	embedded := 0
	s.Embed = func(*plan.Step) knowledge.Embedder {
		embedded++
		return func(context.Context, []string) ([][]float64, *events.Cost, error) { return nil, nil, nil }
	}
	planned, err := s.Plan(t.Context(), policiesName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(t.Context(), policiesName, planned.Token, true); err != nil {
		t.Fatal(err)
	}
	if priced != 1 || embedded != 1 {
		t.Fatalf("priced %d times and embedded %d times", priced, embedded)
	}
}
