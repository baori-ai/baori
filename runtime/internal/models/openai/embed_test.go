package openai_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models/openai"
)

func TestAC45TheOpenAIEmbedderCallsTheOneHostItIsPinnedTo(t *testing.T) {
	e := openai.NewEmbedder("sk-test", nil)
	if e.URL != "https://api.openai.com/v1/embeddings" || e.Named != openai.Host || e.Key != "sk-test" {
		t.Fatalf("got %+v", e)
	}
}
