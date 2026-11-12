package main

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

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
		s := serving{options: serveOptions{mode: mode, addr: "127.0.0.1:4317"}, env: func(string) string { return "" }}
		cards := channelsOf(s, table, memory.New())
		if got := cards.Connections(); len(got) != 1 || got[0] != driverSlack {
			t.Errorf("%s: got %v, want slack only", mode, got)
		}
		_, secret, _ := cards.Desk(nil, nil).Verification(driverSlack)
		if (secret != "") != (mode == engine.ModeFakes) {
			t.Errorf("%s: got secret %q, want a fake one on fakes only", mode, secret)
		}
	}
	if _, isFake := slackDriver(serving{options: serveOptions{mode: engine.ModeFakes}}, table,
		driverSlack).(*slack.Fake); !isFake {
		t.Error("got another driver on fakes, want the fake")
	}
	if tokenKey(connections.Connection{}) != "" || consoleOf(serveOptions{console: "http://x"}) != "http://x" {
		t.Error("got a token key or console it was not given")
	}
	if len(channelsOf(serving{}, nil, memory.New()).Connections()) != 0 {
		t.Error("got channels from no table")
	}
}

const signingEnv = "SLACK_SIGNING_SECRET"
