package main

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// @obligation AC-28
func TestTheConsoleSignInCarriesTheStepUpGate(t *testing.T) {
	s, _ := signInServing(t, signInConfig)
	if trusted := callersOf(s, nil); trusted.console == nil || trusted.gate == nil {
		t.Fatalf("a configured console got %+v", trusted)
	}
	onEgret := strings.Replace(signInConfig, `"entries":["support"]}}`, `"entries":["support"],"kind":"egret"}}`, 1)
	s, logged := signInServing(t, onEgret)
	if trusted := callersOf(s, nil); trusted.console != nil || trusted.gate != nil {
		t.Fatalf("an Egret console with no exchange key got %+v", trusted)
	}
	if !strings.Contains(logged.String(), framewire.ExchangeKey) {
		t.Fatalf("the log does not name the missing setting: %s", logged.String())
	}
}

func TestAHalfSetBroadcasterStopsTheGuard(t *testing.T) {
	half := func(key string) string {
		if key == framewire.PusherHost {
			return "http://soketi.test"
		}
		return ""
	}
	_, _, err := wire(context.Background(), serving{options: options(t), logger: slog.New(slog.DiscardHandler), env: half})
	if err == nil || !strings.Contains(err.Error(), framewire.PusherSecret) {
		t.Fatalf("a half-set broadcaster gave %v", err)
	}
}

func TestOnAWSTheGuardTakesTheDynamoFrontDesk(t *testing.T) {
	values := map[string]string{
		storewire.KeyTarget: storewire.TargetAWS, storewire.KeyDeskTable: "desk", "AWS_REGION": sampleRegion,
	}
	desk := deskOf(serving{env: func(key string) string { return values[key] }}, memory.New())
	if _, inside := desk.(*frontdesk.Inside); desk == nil || inside {
		t.Fatalf("on AWS the guard took %T", desk)
	}
}
