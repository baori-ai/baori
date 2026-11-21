package server_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/server"
)

func confirmed(id string) http.Header {
	return http.Header{stepup.HeaderChallenge: {id}, stepup.HeaderConfirmation: {"confirmed-" + id}}
}

// @obligation AC-35
func TestGuardedRouteConfirmationReplayRefused(t *testing.T) {
	s := newConsoleSite(t, gated(newGate()))
	session := s.signIn()
	body := `{"kind":"customer","id":"c1"}`
	asked := s.guardedCall("/api/subjects/erase", body, session, nil)
	done := s.guardedCall("/api/subjects/erase", body, session, confirmed(asked.challenge))
	if done.code != "" || done.status == http.StatusUnauthorized || done.status == http.StatusGone {
		t.Fatalf("the confirmed erase was refused: %+v", done)
	}
	if again := s.guardedCall("/api/subjects/erase", body, session, confirmed(asked.challenge)); again.status !=
		http.StatusGone || again.code != stepup.CodeUsed {
		t.Fatalf("a replayed confirmation got %+v", again)
	}
	next := s.guardedCall("/api/subjects/erase", body, session, nil)
	other := s.guardedCall("/api/subjects/show", body, session, confirmed(next.challenge))
	if other.status != http.StatusForbidden || other.code != stepup.CodeMismatch {
		t.Fatalf("a confirmation for another action got %+v", other)
	}
}

// @obligation AC-29
func TestHighRiskAnswerAsksForAnActionBoundChallenge(t *testing.T) {
	r := &reconfirmSite{clock: &setClock{at: time.Now()}, logs: &bytes.Buffer{}}
	logger := slog.New(slog.NewTextHandler(r.logs, nil))
	r.consoleSite = newConsoleSite(t, func(o *server.Options) {
		r.live = engine.New(engine.Options{
			Approvers: approverstest.Shop(), Store: o.Store, Worker: workertest.New(), Hub: o.Hub, Clock: r.clock,
			Logger: logger, Mode: engine.ModeLive,
		})
		o.Engine, o.Logger, o.StepUp = r.live, logger, newGate()
	})
	t.Cleanup(r.live.Close)
	var p plan.Plan
	_ = json.Unmarshal([]byte(highRiskPlan), &p)
	if _, err := r.live.Start(engine.StartRequest{Plan: &p, Input: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	r.live.Wait()
	session := r.signIn()
	same := http.Header{originHeader: {consoleOrigin}}
	status, body := r.answer(session, same, 1)
	var asked struct {
		Code      string `json:"code"`
		Challenge struct {
			ID string `json:"id"`
		} `json:"challenge"`
	}
	_ = json.Unmarshal([]byte(body), &asked)
	if status != http.StatusUnauthorized || asked.Code != stepup.CodeStepUpRequired {
		t.Fatalf("a high-risk answer on a fresh sign-in was not asked to step up: %d %s", status, body)
	}
	retry := confirmed(asked.Challenge.ID)
	retry.Set(originHeader, consoleOrigin)
	if other, _ := r.answer(session, retry, 2); other != http.StatusForbidden {
		t.Fatalf("the confirmation answered another answer body: %d", other)
	}
	if status, body = r.answer(session, retry, 1); status != http.StatusOK {
		t.Fatalf("the confirmed answer was refused: %d %s", status, body)
	}
}
