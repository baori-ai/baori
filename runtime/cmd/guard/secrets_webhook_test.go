package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/models"
)

func TestAC62AModelConnectionKeepsItsDriversBackgroundModeThroughTheSecretsReader(t *testing.T) {
	t.Run("AC-62: a model connection keeps its drivers background mode through the secrets reader", func(t *testing.T) {
		s := modelsServing(t, map[string]string{keyName: sentinelKey}, "--models-live")
		withSecrets(&s)
		for driver, want := range map[string]bool{driverOpenAI: true, driverAnthropic: false} {
			caller, err := callerOf(s, anthropicTable(driver), "anthropic")
			if err != nil {
				t.Fatal(err)
			}
			if _, has := models.BackgroundOf(caller); has != want {
				t.Errorf("%s has background mode %v, want %v", driver, has, want)
			}
		}
	})
}

func TestAC57TheGuardsModelWebhookRefusesAnUnsignedDeliveryAndOneWithNoSecret(t *testing.T) {
	t.Run("AC-57: the guards model webhook refuses an unsigned delivery and one with no secret", func(t *testing.T) {
		planted := map[string]string{"OPENAI_WEBHOOK_SECRET": "whsec_c2VjcmV0"} //nolint:gosec // a planted test value
		s := modelsServing(t, planted, "--models-live")
		e := engine.New(engine.Options{Logger: discard()})
		t.Cleanup(e.Close)
		hook := modelWebhooks(s, e)
		answers := map[string]int{"openai": http.StatusUnauthorized, "other": http.StatusServiceUnavailable}
		for connection, want := range answers {
			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, callback.Path+connection,
				strings.NewReader(`{"type":"response.completed","data":{"id":"resp_1"}}`))
			req.SetPathValue("connection", connection)
			rec := httptest.NewRecorder()
			hook.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Errorf("%s answered %d, want %d", connection, rec.Code, want)
			}
		}
	})
}
