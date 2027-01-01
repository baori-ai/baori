package models_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/anthropic"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
	"github.com/baori-ai/baori/runtime/internal/models/openai"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
)

// always answers every request with one status and an empty body.
type always int

func (a always) Do(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(a), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
}

// @obligation AC-59
func TestAC59A429OfAModelCallIsToldToTheLoopItIsMadeIn(t *testing.T) {
	request := models.Request{Model: "m", Prompt: "Classify.", Input: map[string]any{}, MaxTokens: 8}
	chatOf := func(status always) *chat.Client {
		return &chat.Client{URL: "https://chat.test/v1", Named: "chat.test", Key: "k", Doer: status}
	}
	calls := map[string]func(context.Context, always){
		"a messages call": func(ctx context.Context, status always) { anthropic.New("k", status).Call(ctx, request) },
		"chat":            func(ctx context.Context, status always) { chatOf(status).Call(ctx, request) },
		"openai in the background": func(ctx context.Context, status always) {
			openai.New("k", status).Start(ctx, request, nil)
		},
	}
	for name, call := range calls {
		ctx, seen := ratelimit.Watch(context.Background())
		call(ctx, http.StatusServiceUnavailable)
		if seen.Take() {
			t.Errorf("%s: a 503 was told as a rate limit", name)
		}
		call(ctx, http.StatusTooManyRequests)
		if !seen.Take() {
			t.Errorf("%s: a 429 was not told", name)
		}
	}
}
