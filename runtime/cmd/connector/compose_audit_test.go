//go:build dockerproofs

package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// settingsURL is the egret_settings database the audit proof names to the connector, as the settings user.
//
//nolint:gosec // a throwaway test password
const settingsURL = "postgres://egret_settings:settings@postgres:5432/baori?sslmode=disable"

// standInAuditReport is GET /stand-in/audit: the batches sent, the confirmation the connector reported and whether it
// verifies under the enrolled server key.
type standInAuditReport struct {
	Sent         int                      `json:"sent"`
	Confirmation *egret.AuditConfirmation `json:"confirmation"`
	Verified     bool                     `json:"verified"`
}

// @obligation AC-22
// @obligation AC-29
// TestComposeTheStandInsAuditBatchIsConfirmed is audit delivery under compose: the connector starts with an
// egret_settings database, syncs with the stand-in Egret, takes its two-event batch, and the next report carries the
// confirmation, which /stand-in/audit shows at last_sequence 2 with a signature that verifies under the server key.
func TestComposeTheStandInsAuditBatchIsConfirmed(t *testing.T) {
	keys := newRoadKeys(t)
	p := bringUpWith(t, stagingEnv, signed(t, keys.policy(), keys.one), func(p *proof) { settingsDatabase(t, p) })
	var report standInAuditReport
	deadline := time.Now().Add(waitWithin)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for p.call(http.MethodGet, standInURL+"/stand-in/audit", nil, &report) != nil || report.Confirmation == nil {
		if time.Now().After(deadline) {
			t.Fatalf("no audit confirmation reached the stand-in within %s (%+v)\n%s", waitWithin, report, p.logs())
		}
		<-tick.C
	}
	if c := report.Confirmation; c.LastSequence != 2 || c.Refused != "" || !report.Verified || report.Sent < 1 {
		t.Fatalf("/stand-in/audit answered %+v with confirmation %+v", report, c)
	}
}

// settingsDatabase starts compose's postgres, makes the settings user and the egret_settings schema it owns, as the
// console makes them, and names the database to the connector before it starts.
func settingsDatabase(t *testing.T, p *proof) {
	t.Helper()
	if err := p.compose("up", "-d", "--wait", "postgres"); err != nil {
		t.Fatalf("starting postgres: %v", err)
	}
	for _, statement := range []string{
		`create role egret_settings login password 'settings'`,
		`create schema egret_settings authorization egret_settings`,
	} {
		out, err := p.output("docker", "compose", "-p", project, "-f", "docker/compose.yaml", "exec", "-T", "postgres",
			"psql", "-U", "baori", "-d", "baori", "-v", "ON_ERROR_STOP=1", "-c", statement)
		if err != nil {
			t.Fatalf("%s: %v\n%s", statement, err, out)
		}
	}
	p.env = append(p.env, "BAORI_TEST_EGRET_SETTINGS_URL="+settingsURL)
}
