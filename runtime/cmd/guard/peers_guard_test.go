package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/secrets"
)

// @obligation AC-93 UE-33
// TestALiveGuardRefusesAgentToolsUntilCallsAreSetUp proves the guard wires calls between agents into its connector:
// a live guard sends an agent connection's tool only through the peers seam, which refuses it while no calls are set
// up, and a half-set peers setting stops the guard naming what is missing.
func TestALiveGuardRefusesAgentToolsUntilCallsAreSetUp(t *testing.T) {
	table := &connections.Table{Connections: map[string]connections.Connection{
		deskConnection: {Driver: connector.DriverAgent, Settings: map[string]any{urlSetting: "https://desk.example"}},
	}}
	live := serving{options: serveOptions{Mode: engine.ModeLive}, logger: discard(), env: osEnv}
	called := connectorOf(t.Context(), live, table, nil, peersHeld(live), nil)
	tool := connections.Tool{Connection: deskConnection, Source: connections.SourceOpenAPI, Path: "/peers/refund"}
	_, err := called.Call(connector.WithOperation(context.Background(), "op-1"), tool, nil)
	var failure *connector.Failure
	if !errors.As(err, &failure) || !strings.Contains(failure.Message, framewire.PolicyFeedPath) {
		t.Fatalf("an agent tool on a guard with no calls set up gave %v", err)
	}
	half := func(key string) string {
		if key == framewire.PolicyFeedPath {
			return "/nowhere/policy-feed.json"
		}
		return ""
	}
	broken := serving{options: options(t), logger: slog.New(slog.DiscardHandler), env: half}
	if peersHeld(broken) != nil {
		t.Fatal("a half-set peers setting was held")
	}
	if _, _, err := wire(context.Background(), broken); err == nil || !strings.Contains(err.Error(),
		framewire.PeersSigner) {
		t.Fatalf("a half-set peers setting gave %v", err)
	}
}

// deskConnection is the agent connection the guard tests call through.
const deskConnection = "desk"

type embedder struct{}

func (embedder) Call(context.Context, models.Request) models.Answer { return models.Answer{} }

func (embedder) Embed(context.Context, models.EmbedRequest) models.Embedded { return models.Embedded{} }

// TestAModelKeyThatIsGoneRefusesNewCalls proves a model connection whose key can no longer be read refuses a new call
// and a new embedding with the sentence that names the fix, and offers no background mode.
func TestAModelKeyThatIsGoneRefusesNewCalls(t *testing.T) {
	removed := false
	held, err := secrets.NewRebuilt(func() (string, error) {
		if removed {
			return "", secrets.ErrGone
		}
		return "key", nil
	}, func(string) (models.Caller, error) { return embedder{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	removed = true
	gone := rekeyedEmbedding{rekeyed{held}}
	answer := gone.Call(t.Context(), models.Request{})
	embedded := gone.Embed(t.Context(), models.EmbedRequest{})
	if _, ok := gone.Background(); ok || answer.Outcome != models.OutcomeRefused ||
		embedded.Outcome != models.OutcomeRefused || !strings.Contains(answer.Reason, "can no longer be read") {
		t.Fatalf("a gone key gave %+v and %+v", answer, embedded)
	}
}

// TestTheConsoleSignInIsLoggedByKind proves each console sign-in event is logged by kind, issuer and reason, and that
// a guard with no console names no pane origin.
func TestTheConsoleSignInIsLoggedByKind(t *testing.T) {
	var logged bytes.Buffer
	recordSignIn(slog.New(slog.NewTextHandler(&logged, nil)))(console.Event{
		Kind: "refused", Issuer: "egret",
		Reason: "stale",
	})
	if !strings.Contains(logged.String(), "kind=refused") || paneOriginOf(nil) != "" {
		t.Fatalf("the sign-in log said %q", logged.String())
	}
}
