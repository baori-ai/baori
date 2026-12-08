package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestAC38TheRunPageLinkReachesTheConsoleWhateverTheListenAddress(t *testing.T) {
	cases := map[string]string{
		":8080": "http://localhost:8080", "0.0.0.0:4317": "http://localhost:4317", "[::]:4317": "http://localhost:4317",
		"127.0.0.1:9": "http://127.0.0.1:9", "http://guard.local:80": "http://guard.local:80", "nohost": "http://nohost",
	}
	for addr, want := range cases {
		if got := consoleOf(serveOptions{Addr: addr}); got != want {
			t.Errorf("%s: got %s, want %s", addr, got, want)
		}
	}
}

func TestAC25AGuardOnAFreePortSignsItsWebhookAddressWithThePortItGot(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	got := consoleOf(bound(serveOptions{Addr: "127.0.0.1:0"}, listener))
	if want := "http://" + listener.Addr().String(); got != want || strings.HasSuffix(got, ":0") {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestAFreePortKeepsTheHostAsGivenAndTakesOnlyThePort(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	for addr, want := range map[string]string{"localhost:0": "localhost:" + port, ":0": ":" + port} {
		if got := bound(serveOptions{Addr: addr}, listener).Addr; got != want {
			t.Errorf("%s: got %s, want %s", addr, got, want)
		}
	}
}

func TestALiveGuardWithACRMRouteAndNoConsoleWarnsOnceNamingIt(t *testing.T) {
	route := entries.Route{
		Kind: entries.KindWebhook, Source: "hubspot-leads", Address: "/webhooks/hubspot-leads",
		Signing: &entries.Signing{Scheme: signing.SchemeHubSpot},
	}
	texts := entries.Route{
		Kind: entries.KindWebhook, Source: "twilio-texts", Address: "/webhooks/twilio-texts",
		Signing: &entries.Signing{Scheme: signing.SchemeTwilio},
	}
	table := &entries.Table{Routes: []entries.Route{route, route, texts}}
	for _, held := range []serveOptions{
		{Mode: engine.ModeLive},
		{Mode: engine.ModeLive, Console: "https://guard.example.com"},
		{Mode: engine.ModeFakes},
	} {
		var logged bytes.Buffer
		routes := entries.NewSource("")
		setEntries(routes, table, serving{options: held, logger: slog.New(slog.NewTextHandler(&logged, nil))})
		want := 0
		if held.Mode == engine.ModeLive && held.Console == "" {
			want = 1
		}
		if got := strings.Count(logged.String(), "level=WARN"); got != want || routes.Table() != table ||
			want == 1 && !strings.Contains(logged.String(), "/webhooks/hubspot-leads, /webhooks/twilio-texts") {
			t.Errorf("%+v logged %q", held, logged.String())
		}
	}
}

func TestAC35TheGuardHoldsAChannelForEachSignedSlackConnection(t *testing.T) {
	table := &connections.Table{Connections: map[string]connections.Connection{
		driverSlack: {
			Driver: driverSlack, Env: []connections.EnvKey{{Setting: keySetting, Key: "SLACK_BOT_TOKEN"}},
			Signing: &connections.Signing{Scheme: driverSlack, Secret: signingEnv},
		},
		"loose":  {Driver: driverSlack},
		"orders": {Driver: "http"},
	}}
	for _, mode := range []string{engine.ModeFakes, engine.ModeLive} {
		s := serving{options: serveOptions{Mode: mode, Addr: "127.0.0.1:4317"}, env: func(string) string { return "" }}
		cards := channelsOf(s, table, memory.New())
		if got := cards.Connections(); len(got) != 1 || got[0] != driverSlack {
			t.Errorf("%s: got %v, want slack only", mode, got)
		}
		_, secret, _ := cards.Desk(nil, nil).Verification(driverSlack)
		if (secret != "") != (mode == engine.ModeFakes) {
			t.Errorf("%s: got secret %q, want a fake one on fakes only", mode, secret)
		}
	}
	if _, isFake := slackDriver(serving{options: serveOptions{Mode: engine.ModeFakes}}, table,
		driverSlack).(*slack.Fake); !isFake {
		t.Error("got another driver on fakes, want the fake")
	}
	if tokenKey(connections.Connection{}) != "" || consoleOf(serveOptions{Console: "http://x"}) != "http://x" {
		t.Error("got a token key or console it was not given")
	}
	if len(channelsOf(serving{}, nil, memory.New()).Connections()) != 0 {
		t.Error("got channels from no table")
	}
}

const signingEnv = "SLACK_SIGNING_SECRET"

func TestAC20TheGuardHostsSignInLiveWithItsKeyAndADurableStoreOnly(t *testing.T) {
	key := strings.Repeat("ab", 32)
	table := &connections.Table{Connections: map[string]connections.Connection{}}
	live := serveOptions{Mode: engine.ModeLive, Console: guardConsole}
	env := func(name string) string {
		if name == memoryrules.KeyEnv {
			return key
		}
		return ""
	}
	if signInRoutes(serving{options: live, env: env}, table) != nil {
		t.Fatal("a guard with no kept store must host no sign-in")
	}
	held := &kept{Store: memory.New()}
	s := serving{options: live, env: env, kept: held, logger: slog.New(slog.DiscardHandler)}
	first := signInsOf(s, table)
	if first == nil || signInsOf(s, table) != first || signInRoutes(s, table) == nil {
		t.Fatal("a live guard with its key and store must host one sign-in")
	}
	if connectorOf(context.Background(), s, table, nil, nil, nil) == nil {
		t.Fatal("a live guard with sign-ins must hold a connector that reads them")
	}
	if first.RedirectAddress() != "https://guard.example/sign-in/back" {
		t.Fatalf("AC-20 the redirect must come from the console address, got %s", first.RedirectAddress())
	}
	for _, off := range []serving{
		{options: serveOptions{Mode: "replay"}, env: env, kept: &kept{Store: memory.New()}},
		{options: live, env: func(string) string { return "" }, kept: &kept{Store: memory.New()}},
		{options: live, env: func(string) string { return "zz" }, kept: &kept{Store: memory.New()}},
		{options: live, env: env, kept: &kept{Store: noSignIns{memory.New()}}},
	} {
		if signInsOf(off, table) != nil {
			t.Fatalf("got a sign-in for %+v", off.options)
		}
	}
}

func TestAC57AFakesGuardHostsSignInWithNoKeySet(t *testing.T) {
	table := &connections.Table{Connections: map[string]connections.Connection{}}
	s := serving{
		options: serveOptions{Mode: engine.ModeFakes, Console: "http://localhost:4000"},
		env:     func(string) string { return "" }, kept: &kept{Store: memory.New()}, logger: slog.New(slog.DiscardHandler),
	}
	if signInRoutes(s, table) == nil {
		t.Fatal("AC-57 a fakes guard must host the sign-in pages with no key and no client id")
	}
}

type noSignIns struct {
	store.Store
}

func TestAC57AFakesGuardTakesTheMemoryKeyWhenItIsSet(t *testing.T) {
	key := strings.Repeat("cd", 32)
	s := serving{options: serveOptions{Mode: engine.ModeFakes}, env: func(string) string { return key }}
	root, err := signInRoot(s)
	if err != nil || hex.EncodeToString(root) != key {
		t.Fatalf("AC-57 a set key seals the fakes sign-ins too, got %x %v", root, err)
	}
	if reasonOf(nil) != "" || reasonOf(errors.New("down")) != "down" {
		t.Fatal("a reason is the error's sentence, or nothing")
	}
}
