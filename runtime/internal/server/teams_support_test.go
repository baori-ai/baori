package server_test

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/teams"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The Teams connection of the site: its tenant, the bot's app id and its env key, the channel's thread, and each
// person's Microsoft directory object id.
const (
	teamsChannel  = "teams"
	teamsTenant   = "11111111-2222-3333-4444-555555555555"
	teamsApp      = "fake-app-id"
	teamsAppEnv   = "TEAMS_APP_ID"
	teamsThread   = "19:refund@thread.tacv2"
	saraTeams     = "0b1c2d3e-0000-4000-8000-00000000a001"
	mayaTeams     = "0b1c2d3e-0000-4000-8000-00000000a002"
	kimTeams      = "0b1c2d3e-0000-4000-8000-00000000a003"
	nobodyTeams   = "0b1c2d3e-0000-4000-8000-00000000a009"
	teamsGuest    = "29:1presser"
	financeRole   = "finance"
	changeRefused = "change-refused"
)

const teamsApprovers = `{"format":1,"people":{
"kim":{"roles":["warehouse"],"channels":{"slack":"U03WAREHOUSE","teams":"` + kimTeams + `"}},
"maya":{"roles":["finance"],"channels":{"slack":"U02FINANCE1","teams":"` + mayaTeams + `"}},
"sara":{"roles":["support-lead"],"channels":{"slack":"U01SUPPORT1","teams":"` + saraTeams + `"}}}}`

var errOutsideHost = errors.New("the host is outside the connection's hosts")

func declaredHost(host string) error {
	if host == "smba.trafficmanager.net" {
		return nil
	}
	return errOutsideHost
}

// newTeamsSite is the Slack site with a Teams channel beside it, on the Teams fake, its presses checked with the
// teams scheme against the fake's published key.
func newTeamsSite(t *testing.T, sh shape) *slackSite {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	fake, err := teams.NewFake(teams.FakeOptions{Tenant: teamsTenant, Reach: declaredHost, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	sh.teams = fake
	s := newSlackSite(t, sh)
	s.writeApprovers(teamsApprovers)
	return s
}

// teamsPress sends a press over the answers entry as Teams would, with a token for this bot signed now.
func teamsPress(s *slackSite, press channels.Press) (int, string) {
	s.t.Helper()
	return teamsFrom(s, press, teamsTenant, s.clock.Now())
}

func teamsFrom(s *slackSite, press channels.Press, tenant string, at time.Time) (int, string) {
	s.t.Helper()
	header := teamsFake(s).Token(teamsApp, at, teams.FakeService)
	return s.postTo("/webhooks/teams/answers", header, teams.Activity(press, tenant, teams.FakeService))
}

func teamsFake(s *slackSite) *teams.Fake {
	return s.teams
}

func teamsButton(kind, user string, approval store.Approval) channels.Press {
	return channels.Press{
		Kind: kind, User: user, Approval: approval.ID, Revision: approval.Revision, Trigger: teamsGuest,
		Ref: teamsThread + ";messageid=1793714400001",
	}
}

// teamsSent lists the Teams fake's calls of one kind, their bodies as text.
func teamsSent(s *slackSite, method string) []string {
	bodies := []string{}
	for _, call := range teamsFake(s).Sent() {
		if call.Method == method {
			bodies = append(bodies, string(call.Body))
		}
	}
	return bodies
}

func expectSaid(t *testing.T, status int, body, words string) {
	t.Helper()
	if status != http.StatusOK || !strings.Contains(body, words) {
		t.Errorf("got %d %s, want the presser alone to read %q", status, body, words)
	}
}
