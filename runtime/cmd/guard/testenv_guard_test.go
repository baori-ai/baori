package main

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine"
)

// @obligation UE-31 UE-32 UE-33
// TestUE33AGuardWithATestEnvironmentWrapsItsMailAndRefusesHalfASetting proves guard serve wires the test environment
// (ruling 9): a live guard's mail seam is the held-mail wrapper, which holds a message while the policy feed is closed,
// and a held folder with no feed stops the guard naming the missing setting.
func TestUE33AGuardWithATestEnvironmentWrapsItsMailAndRefusesHalfASetting(t *testing.T) {
	dir := t.TempDir()
	settings := map[string]string{
		framewire.HeldFolder: filepath.Join(dir, "held"), framewire.PolicyFeedPath: filepath.Join(dir, "feed.json"),
		framewire.PeersEnvironment: "staging", "BAORI_MEMORY_KEY": strings.Repeat("07", 32),
	}
	env := func(key string) string { return settings[key] }
	live := serving{options: serveOptions{Mode: engine.ModeLive}, logger: discard(), env: env}
	testEnv, err := framewire.NewTestEnv(framewire.Inputs{Env: env, Now: live.clockNow(), Logger: discard()}, nil)
	if err != nil || testEnv == nil {
		t.Fatalf("the test environment gave %v %v", testEnv, err)
	}
	table := &connections.Table{Connections: map[string]connections.Connection{}}
	called := connectorOf(t.Context(), live, table, nil, nil, testEnv)
	mail := called.(*connector.Live).Mail
	out, err := mail.Run(context.Background(), connections.Tool{Connection: "company-mail"},
		map[string]any{"to": "someone@example.org", "subject": "hello"})
	if err != nil || out.(map[string]any)["held"] != true {
		t.Fatalf("a message on a closed feed gave %+v %v", out, err)
	}
	if testEnv.AdmitRun() == nil && testEnv.Guard() == nil {
		t.Fatal("the test environment has no guard")
	}
	delete(settings, framewire.PolicyFeedPath)
	broken := serving{options: options(t), logger: slog.New(slog.DiscardHandler), env: env}
	if _, _, err := wire(context.Background(), broken); err == nil ||
		!strings.Contains(err.Error(), framewire.PolicyFeedPath) {
		t.Fatalf("a held folder with no feed gave %v", err)
	}
}
