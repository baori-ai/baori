//go:build livesmoke

package connector_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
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
	output, err := executor.Run(ctx, tool, input)
	if err != nil {
		t.Fatal(err)
	}
	fields, _ := output.(map[string]any)
	t.Logf("smoke read answered with %d fields", len(fields))
}
