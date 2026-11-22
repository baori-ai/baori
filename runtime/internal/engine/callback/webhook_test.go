package callback_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

const otherSecret = "whsec_" + "b3RoZXItc2VjcmV0LWtleQ=="

// AC-57: a callback that is unsigned or wrongly signed is refused, and nothing reads the run database.
func TestAC57AnUnsignedOrWronglySignedCallbackIsRefusedAndTheRunDatabaseIsNotRead(t *testing.T) {
	t.Run("AC-57: an unsigned or wrongly signed callback is refused and the run database is not read", func(t *testing.T) {
		f := newFixture()
		answered := 0
		hook := callback.Webhook{
			Connection: connection, Tenant: "t1", Secret: func() (string, error) { return hookSecret, nil },
			Desk: frontdesk.NewInside(time.Now), Provider: callback.Provider{Models: modelsOf(f)}, Now: time.Now,
			Answer: func(tickets.Ref, any) (bool, error) {
				answered++
				return true, nil
			},
			Logger: slog.New(slog.DiscardHandler),
		}
		body := `{"id":"evt_1","type":"response.completed","data":{"id":responseOne}}`
		for name, header := range map[string]http.Header{
			"unsigned":       {},
			"wrongly signed": signed("evt_1", body, time.Now(), otherSecret),
			"another body":   signed("evt_1", `{"id":"evt_1"}`, time.Now(), hookSecret),
			"signature blank": func() http.Header {
				h := signed("evt_1", body, time.Now(), hookSecret)
				h.Del("webhook-signature")
				return h
			}(),
		} {
			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, callback.Path+connection,
				bytes.NewBufferString(body))
			req.Header = header
			rec := httptest.NewRecorder()
			hook.ServeHTTP(rec, req)
			expect(t, name, rec.Code, http.StatusUnauthorized)
		}
		_, fetched, _ := f.counts()
		expect(t, "answers given", answered, 0)
		expect(t, "responses fetched", fetched, 0)
	})
}

// AC-58: a provider's delivery replayed after use, forged, or sent after its time passed neither resumes nor changes
// the run.
func TestAC58AReplayedForgedOrExpiredDeliveryNeitherResumesNorChangesTheRun(t *testing.T) {
	t.Run("AC-58: a replayed forged or expired delivery neither resumes nor changes the run", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			kept, f := storetest.Open(t), newFixture()
			g := newGuard(t, kept, f, frontdesk.NewInside(time.Now), engine.Options{})
			waiting := g.start(planOf(t, callbackHead, quietStep+`}`))
			used := g.start(planOf(t, callbackHead, quietStep+`}`))
			f.finish(responseOne, "parcel")
			f.finish("resp_2", "letter")
			expect(t, "forged", g.deliver("evt_1", responseOne, time.Now(), otherSecret), http.StatusUnauthorized)
			expect(t, "expired", g.deliver("evt_1", responseOne, time.Now().Add(-6*time.Minute), hookSecret),
				http.StatusUnauthorized)
			run, _ := loaded(t, kept, waiting)
			expect(t, "the run after a forged and an expired delivery", run.Status, store.RunWaiting)
			expect(t, "the first use", g.deliver("evt_2", "resp_2", time.Now(), hookSecret), http.StatusOK)
			before, _ := kept.Events(used, 0)
			expect(t, "replayed", g.deliver("evt_2", "resp_2", time.Now(), hookSecret), http.StatusOK)
			expect(t, "replayed under a new id", g.deliver("evt_3", "resp_2", time.Now(), hookSecret), http.StatusOK)
			after, _ := kept.Events(used, 0)
			expect(t, "events after the replays", len(after), len(before))
			run, _ = loaded(t, kept, used)
			expect(t, "the used run", run.Status, store.RunCompleted)
		})
	})
}

// FR-59: a delivery the guard cannot take now is not marked seen, so the provider's retry is taken.
func TestFR59ADeliveryThatCannotBeTakenIsRetriedAndOneOfAnotherKindIsAcknowledged(t *testing.T) {
	f := newFixture()
	desk := frontdesk.NewInside(time.Now)
	failing := errors.New("the run database is down")
	hook := callback.Webhook{
		Connection: connection, Tenant: "t1", Secret: func() (string, error) { return hookSecret, nil }, Desk: desk,
		Provider: callback.Provider{Models: modelsOf(f), Steps: stepsOf(func(string, string) (store.StepResult, error) {
			return store.StepResult{Status: events.StatusWaiting, Output: map[string]any{
				callback.KeyResponse: "resp_9", "connection": connection,
			}}, nil
		})},
		Now: time.Now, Logger: slog.New(slog.DiscardHandler),
		Answer: func(tickets.Ref, any) (bool, error) { return false, failing },
	}
	g := &guard{t: t, hook: hook, engine: engine.New(engine.Options{Logger: slog.New(slog.DiscardHandler)})}
	defer g.engine.Close()
	f.metadata["resp_9"] = map[string]string{"run": firstRun, "step": stepPath, "attempt": "1"}
	f.finish("resp_9", "parcel")
	expect(t, "an answer that fails", g.deliver("evt_1", "resp_9", time.Now(), hookSecret), http.StatusBadGateway)
	g.hook.Answer = func(tickets.Ref, any) (bool, error) { return false, tickets.ErrAnswered }
	expect(t, "its retry", g.deliver("evt_1", "resp_9", time.Now(), hookSecret), http.StatusOK)
	g.hook.Secret = func() (string, error) { return "", errors.New("unreadable") }
	expect(t, "an unreadable secret", g.deliver("evt_2", "resp_9", time.Now(), hookSecret), http.StatusServiceUnavailable)
	expect(t, "the secret name", callback.SecretName("open-ai"), "OPEN_AI_WEBHOOK_SECRET")
	_, seen, err := desk.Get(context.Background(), frontdesk.Key{
		Tenant: "t1", Kind: frontdesk.WebhookDedup, Name: "model:openai:evt_1",
	})
	expect(t, "the retried delivery marked seen", seen && err == nil, true)
}
