package anthropic_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/anthropic"
)

func TestAC20LiveSmokeAnswersUnderFiveCents(t *testing.T) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" || os.Getenv("BAORI_LIVE_SMOKE") != "1" {
		t.Skip("set ANTHROPIC_API_KEY and BAORI_LIVE_SMOKE=1 to spend real tokens")
	}
	client := anthropic.New(key, http.DefaultClient)
	answer := client.Call(context.Background(), models.Request{
		Model: "claude-haiku-4-5-20251001", Prompt: "Classify the support ticket.", MaxTokens: 64,
		Input:  map[string]any{"subject": "Refund please", "body": "Order 1042 arrived broken."},
		Schema: json.RawMessage(`{"type":"object","required":["type"],"properties":{"type":{"type":"string"}}}`),
	})
	entry := models.Entry{Driver: "anthropic", Model: "m", Price: models.Price{In: 1, Out: 5, Currency: "USD"}}
	cost := entry.Cost(answer.TokensIn, answer.TokensOut)
	if answer.Outcome != models.OutcomeAnswered || answer.TokensIn == 0 || cost.Money.Amount >= 0.05 {
		t.Fatalf("answer %+v cost %+v", answer, cost.Money)
	}
}
