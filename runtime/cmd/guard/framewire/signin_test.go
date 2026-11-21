package framewire

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
)

func egretConsole() callers.Console {
	return callers.Console{
		Issuer:      callers.Issuer{Name: "egret", URL: egretOrigin, Kind: "egret"},
		Environment: "env-1", Company: "acme",
	}
}

// @obligation AC-28
func TestSignInGatesEveryConsole(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	generic, err := NewSignIn(SignInInputs{Env: settings{}.env, Now: at, Logger: logger})
	if err != nil || generic.Gate == nil || generic.fresh == nil || generic.exchanger != nil {
		t.Fatalf("a generic issuer gave %+v %v", generic, err)
	}
	var options console.Options
	generic.Wire(&options)
	if options.Holder == nil || options.Exchanger != nil {
		t.Fatal("a generic console was not given the gate alone")
	}
	made := &console.Service{}
	generic.Bind(made)
	if generic.fresh.Service != made {
		t.Fatal("the fresh confirmations were not bound to the console")
	}
}

func TestSignInOnEgretExchangesTheCode(t *testing.T) {
	made := &console.Service{}
	in := SignInInputs{Console: egretConsole(), Env: settings{}.env, Now: at, Logger: slog.New(slog.DiscardHandler)}
	if _, err := NewSignIn(in); !errors.Is(err, errNoExchangeKey) {
		t.Fatalf("an Egret console with no exchange key gave %v", err)
	}
	in.Env = settings{ExchangeKey: "not a key"}.env
	if _, err := NewSignIn(in); err == nil {
		t.Fatal("a broken exchange key was accepted")
	}
	in.Env = settings{ExchangeKey: signerKey(t), Snapshot: "7"}.env
	onEgret, err := NewSignIn(in)
	if err != nil || onEgret.exchanger == nil {
		t.Fatalf("an Egret console gave %+v %v", onEgret, err)
	}
	var options console.Options
	onEgret.Wire(&options)
	onEgret.Bind(made)
	if options.Exchanger == nil || options.Holder == nil {
		t.Fatal("an Egret console was not given its exchange and gate")
	}
}

func TestSignInHelpers(t *testing.T) {
	if snapshotOf(settings{}.env) != nil || snapshotOf(settings{Snapshot: "3"}.env)() != "3" {
		t.Fatal("the snapshot version was not read as set")
	}
	gate := stepup.New(stepup.Config{}, stepup.NewMemoryStore(), wallClock(at), nil)
	if _, err := digestOf(gate)("no-such-challenge"); err == nil {
		t.Fatal("an unknown challenge gave a digest")
	}
	auditTo(slog.New(slog.DiscardHandler))(stepup.AuditRecord{Who: "ana", Kind: "deploy", At: at()})
	clock := wallClock(at)
	if clock.Now() != at() || clock.Sleep(context.Background(), 0) != nil {
		t.Fatal("the wall clock did not read or wait")
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	if clock.Sleep(done, time.Hour) == nil {
		t.Fatal("a cancelled wait did not end")
	}
	if clockFunc(at).Now() != at() {
		t.Fatal("the link clock did not read")
	}
}
