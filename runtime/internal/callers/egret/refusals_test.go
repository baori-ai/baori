package egret_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/egret"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/store"
)

type downNetwork struct{}

func (downNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("down")
}

func TestRefusalWordsAndDefaults(t *testing.T) {
	if !strings.Contains(egret.Refusal{Code: egret.CodeExpired}.Error(), egret.CodeExpired) {
		t.Fatal("a refusal does not name its code")
	}
	bare := egret.New(egret.Options{})
	_, err := bare.Verify("x.y.z", store.ConsolePending{})
	refusedWith(t, err, egret.CodeJWSRefused)
	_, err = bare.Verify(`{"payloadType":"x","payload":"e30=","signatures":[]}`, store.ConsolePending{})
	refusedWith(t, err, egret.CodeSignature)
	w := newWorld(t)
	_, err = w.issuer.Verify("not-a-token", store.ConsolePending{})
	refusedWith(t, err, egret.CodeSignature)
}

func TestExchangeCallFailures(t *testing.T) {
	w := newWorld(t)
	started, code := w.attempt(t)
	plain := consoleConfig()
	plain.Token = "http://egret.example/api/console/exchange"
	key := w.issuerKey(t)
	cases := map[string]egret.Options{
		"plain address": {Console: plain, Keys: w.egret.keys, Key: key, Network: w.egret, Now: w.clock.Now},
		"network down":  {Console: consoleConfig(), Keys: w.egret.keys, Key: key, Network: downNetwork{}, Now: w.clock.Now},
	}
	for name, options := range cases {
		_, err := egret.New(options).Exchange(t.Context(), code, started)
		if err == nil {
			t.Fatalf("%s: the exchange was taken", name)
		}
	}
}

func TestStepUpExchangeFailures(t *testing.T) {
	w := newWorld(t)
	action := stepup.Action{Kind: stepup.KindDeploy, Target: "release-9"}
	challenge, _ := w.gate.Challenge(context.Background(), "egret#user-sara", action)
	key := w.issuerKey(t)
	options := egret.Options{Console: consoleConfig(), Keys: w.egret.keys, Key: key, Network: w.egret, Now: w.clock.Now}
	noHolder := egret.New(options)
	options.Holder, options.Digest = w.gate, func(string) (string, error) { return "", errors.New("unknown") }
	unknown := egret.New(options)
	for name, issuer := range map[string]*egret.Issuer{"no holder": noHolder, "unknown challenge": unknown} {
		started, code := w.stepAttempt(t, challenge.ID)
		if _, err := issuer.Exchange(t.Context(), code, started); err == nil {
			t.Fatalf("%s: the step-up exchange was taken", name)
		}
	}
	w.egret.confirm = func(c *stepup.ConfirmationClaims) { *c = stepup.ConfirmationClaims{} }
	started, code := w.stepAttempt(t, challenge.ID)
	if _, err := w.issuer.Exchange(t.Context(), code, started); err != nil {
		t.Fatalf("a held confirmation that will not verify still signs the person in: %v", err)
	}
	if err := w.gate.Redeem(context.Background(), challenge.ID, "", action); !errors.Is(err, stepup.ErrMismatch) {
		t.Fatalf("an empty confirmation redeemed: %v", err)
	}
}

func (w *world) stepAttempt(t *testing.T, challenge string) (store.ConsolePending, string) {
	t.Helper()
	location := w.start(newBrowser(), console.StartPath+"?challenge="+challenge)
	code := w.egret.authorise(location)
	started, err := w.sessions.TakeConsolePending(digestOf(location.Query().Get("state")), w.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	return started, code
}
