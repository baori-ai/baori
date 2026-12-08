//go:build livesmoke

package connector_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// TestLiveSmokeMakesOneReadThroughTheFence is built only with the livesmoke tag, which the root smoke test sets once
// the owner opts in with BAORI_LIVE_SMOKE=1 and a key. It makes exactly one read, through the real fence, and logs
// only how many fields came back: never the key, the request or the answer.
func TestLiveSmokeMakesOneReadThroughTheFence(t *testing.T) {
	build := os.Getenv("BAORI_SMOKE_BUILD")
	table, err := connections.Load(filepath.Join(build, "connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	tools, err := connections.LoadTools(filepath.Join(build, "tools.json"))
	if err != nil {
		t.Fatal(err)
	}
	tool, ok := tools.Find(os.Getenv("BAORI_SMOKE_TOOL"))
	if !ok || tool.Access != "read" {
		t.Fatalf("the smoke calls a read tool of the build only, and %q is not one", os.Getenv("BAORI_SMOKE_TOOL"))
	}
	var input map[string]any
	if err := json.Unmarshal([]byte(os.Getenv("BAORI_SMOKE_INPUT")), &input); err != nil {
		t.Fatalf("the smoke input is not a JSON object: %v", err)
	}
	executor := &connector.Executor{Tools: tools, Source: connector.Source{
		Table: table, Env: os.Getenv, Logger: slog.New(slog.DiscardHandler),
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if path := os.Getenv("BAORI_SMOKE_STORE"); path != "" {
		executor.Source.Tokens = smokeTokens(ctx, t, table, path)
	}
	output, err := executor.Run(connector.WithActor(ctx, events.Actor{Kind: events.ActorKey, Name: os.Getenv("BAORI_SMOKE_ACTOR")}), tool, input)
	if err != nil {
		t.Fatal(err)
	}
	fields, _ := output.(map[string]any)
	t.Logf("smoke read answered with %d fields", len(fields))
}

// smokeTokens is the guard's custody over the store the smoke kept its test refresh token in.
func smokeTokens(ctx context.Context, t *testing.T, table *connections.Table, path string) *signin.Service {
	t.Helper()
	kept, err := embedded.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = kept.Close() })
	root, err := memory.LiveKey(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	service, err := signin.New(signin.Config{
		Table: table, Store: kept, Key: memorytest.Derive(t, root).SignIn, Env: os.Getenv,
		Network: func(name string) http.RoundTripper { return table.Network(name, connections.Fence{}, 1<<20) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}
