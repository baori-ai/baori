package main

import (
	"errors"
	"log/slog"
	"testing"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/teams"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	teamsTenant    = "11111111-2222-3333-4444-555555555555"
	teamsAppKey    = "TEAMS_APP_ID"
	teamsApproval  = "apr_1"
	teamsTenantKey = "TEAMS_TENANT_ID"
)

func teamsTable(hosts ...string) *connections.Table {
	return &connections.Table{Connections: map[string]connections.Connection{driverTeams: {
		Driver: driverTeams, Settings: map[string]any{}, Hosts: hosts,
		Env: []connections.EnvKey{
			{Setting: tenantSetting, Key: teamsTenantKey}, {Setting: secretSetting, Key: "TEAMS_APP_PASSWORD"},
		},
		Signing: &connections.Signing{Scheme: signing.SchemeTeams, Secret: teamsAppKey},
	}}}
}

func tenantEnv(key string) string {
	if key == teamsTenantKey {
		return teamsTenant
	}
	return ""
}

func TestAC36AFakesGuardPlaysATeamsPressThatVerifiesUnderItsOwnKey(t *testing.T) {
	fakes := serveOptions{Mode: engine.ModeFakes, Addr: "127.0.0.1:4318"}
	s := serving{options: fakes, env: tenantEnv}
	cards := channelsOf(s, teamsTable("smba.trafficmanager.net"), memory.New())
	desk := cards.Desk(nil, nil)
	signed, appID, held := desk.Verification(driverTeams)
	if !held || signed.Scheme != signing.SchemeTeams || signed.Keys == nil || appID == "" {
		t.Fatalf("got %+v %q %t, want the teams scheme with its keys", signed, appID, held)
	}
	press := channels.Press{Kind: channels.PressApprove, User: "0b1c2d3e", Approval: teamsApproval, Revision: 1}
	header, body, played := desk.Fixture(driverTeams, press)
	err := signing.Verify(signing.Request{
		Scheme: signing.SchemeTeams, Secret: appID, Header: header, Body: body, Now: guardclock.Guard().Now(),
		Keys: signed.Keys,
	})
	if !played || err != nil {
		t.Fatalf("got %v, want the played press verified", err)
	}
	driver, _, _ := channelDriver(s, teamsTable("smba.trafficmanager.net"), driverTeams, guardclock.Guard().Now)
	got, err := driver.Pressed(body)
	if err != nil || got.Foreign || got.User != press.User {
		t.Errorf("got %+v %v, want the press of the connection's own tenant", got, err)
	}
}

func TestAC42ATeamsPressIsCheckedAgainstTheConnectionsOwnHosts(t *testing.T) {
	s := serving{options: serveOptions{Mode: engine.ModeFakes}, env: tenantEnv}
	driver, _, _ := channelDriver(s, teamsTable("login.botframework.com"), driverTeams, guardclock.Guard().Now)
	fake := driver.(*teams.Fake)
	press := channels.Press{Kind: channels.PressApprove, User: "0b1c2d3e", Approval: teamsApproval, Revision: 1}
	if _, err := fake.Pressed(fake.Body(press)); !errors.Is(err, channels.ErrOutside) {
		t.Errorf("got %v, want a reply address the connection does not list refused", err)
	}
}

func TestALiveTeamsChannelFetchesItsKeysThroughTheConnectionsFence(t *testing.T) {
	s := serving{
		options: serveOptions{Mode: engine.ModeLive}, env: func(string) string { return "" },
		logger: slog.New(slog.DiscardHandler),
	}
	driver, keys, err := channelDriver(s, teamsTable("smba.trafficmanager.net"), driverTeams, guardclock.Guard().Now)
	if _, isClient := driver.(*teams.Client); !isClient || err != nil {
		t.Fatalf("got %T %v, want the live client", driver, err)
	}
	if _, err := keys("kid"); !errors.Is(err, connections.ErrHostRefused) {
		t.Errorf("got %v, want the key fetch refused by the fence before anything is sent", err)
	}
	table := teamsTable()
	table.Connections["payments"] = connections.Connection{
		Driver: "stripe", Signing: &connections.Signing{Scheme: "stripe", Secret: "STRIPE_SIGNING_SECRET"},
	}
	if got := channelsOf(s, table, memory.New()).Connections(); len(got) != 1 || got[0] != driverTeams {
		t.Errorf("got %v, want the teams channel held", got)
	}
}

func TestAFakesTeamsChannelWithNoTenantPlaysTheFakeOne(t *testing.T) {
	table := teamsTable("smba.trafficmanager.net")
	unset := serving{options: serveOptions{Mode: engine.ModeFakes}, env: func(string) string { return "" }}
	driver, _, _ := channelDriver(unset, table, driverTeams, guardclock.Guard().Now)
	fake := driver.(*teams.Fake)
	got, err := fake.Pressed(fake.Body(channels.Press{Kind: channels.PressRefuse, Approval: teamsApproval, Revision: 1}))
	if err != nil || got.Foreign {
		t.Errorf("got %+v %v, want the fake tenant's own press", got, err)
	}
}
