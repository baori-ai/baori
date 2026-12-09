package auditfeed_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
	"github.com/baori-ai/baori/runtime/internal/egret/egretsettings"
)

// refusedCompany is the refusal the kept answer carries.
const refusedCompany = "audit-company"

// @obligation AC-29
// @obligation AC-21
// TestAC29StartBuildsTheFeedOverTheMigratedSettingsDatabase proves the feed the connector starts with: no settings
// database gives a feed with the kept answer and no settings version; a value that is not a Postgres address stops the
// start naming the setting and never its value; a database the migrations cannot reach does not stop it, logs one line
// naming the setting and never its value, and gives a feed with the kept answer and no settings version.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC29StartBuildsTheFeedOverTheMigratedSettingsDatabase(t *testing.T) {
	dir := t.TempDir()
	kept, _ := json.Marshal(egret.AuditConfirmation{
		ContractVersion: egret.AuditBatchVersion, Company: company, Refused: refusedCompany,
	})
	if err := os.WriteFile(filepath.Join(dir, auditfeed.KeptFile), kept, 0o600); err != nil {
		t.Fatal(err)
	}
	var logged []string
	logf := func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
	feed, err := auditfeed.Start(t.Context(), func(string) string { return "" }, dir, company, logf)
	if err != nil || feed.SettingsSchemaVersion() != 0 || feed.Confirmation() == nil ||
		feed.Confirmation().Refused != refusedCompany {
		t.Fatalf("no settings database gave %v %v", feed, err)
	}
	envOf := func(value string) func(string) string {
		return func(key string) string {
			if key == egretsettings.Setting {
				return value
			}
			return ""
		}
	}
	_, err = auditfeed.Start(t.Context(), envOf("postgres://settings:hunter2@[::1/egret"), dir, company, logf)
	if err == nil || !strings.Contains(err.Error(), egretsettings.Setting) ||
		!strings.Contains(err.Error(), "Postgres address") || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("a value that is not a Postgres address gave %v", err)
	}
	address := "postgres://settings:hunter2@127.0.0.1:1/egret?connect_timeout=1&sslmode=disable" //nolint:gosec // a fake
	feed, err = auditfeed.Start(t.Context(), envOf(address), dir, company, logf)
	line := strings.Join(logged, "\n")
	if err != nil || feed == nil || feed.SettingsSchemaVersion() != 0 || feed.Confirmation() == nil ||
		!strings.Contains(line, egretsettings.Setting) || strings.Contains(line, "hunter2") ||
		strings.Contains(line, "127.0.0.1") {
		t.Fatalf("an unreachable settings database gave %v %v and logged %q", feed, err, line)
	}
}
