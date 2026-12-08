package auditfeed

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/egretsettings"
)

// @obligation AC-35
// @obligation AC-21
// TestAC35AChangedMigrationStopsTheStartAndANewerStoreDoesNot proves what stops the start: a stored migration whose
// file changed stops it naming the version; a store newer than this connector starts, logs the sentence and reports
// the stored highest version; any other migration error starts with nothing kept and no version reported. Every pass
// runs under a deadline of MigrateWithin.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC35AChangedMigrationStopsTheStartAndANewerStoreDoesNot(t *testing.T) {
	var logged []string
	logf := func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }
	o := Options{Ledger: &egretsettings.DB{}, Logf: logf}
	bounded := false
	answer := func(result egretsettings.Result, err error) func(context.Context) (egretsettings.Result, error) {
		return func(ctx context.Context) (egretsettings.Result, error) {
			deadline, ok := ctx.Deadline()
			bounded = ok && time.Until(deadline) <= MigrateWithin
			return result, err
		}
	}
	feed, err := migrated(t.Context(), o, answer(egretsettings.Result{}, &egretsettings.ChecksumError{Version: 2}))
	if feed != nil || !errors.Is(err, egretsettings.ErrChecksum) || !strings.Contains(err.Error(), "migration 2") ||
		!bounded {
		t.Fatalf("a changed migration gave %v %v (bounded %v)", feed, err, bounded)
	}
	ahead := errors.New("egret_settings is at version 9, newer than this connector")
	feed, err = migrated(t.Context(), o, answer(egretsettings.Result{Highest: 9, Ahead: ahead}, nil))
	if err != nil || feed.SettingsSchemaVersion() != 9 || feed.o.Ledger == nil || len(logged) != 1 ||
		logged[0] != ahead.Error() {
		t.Fatalf("a newer store gave %v %v and logged %v", feed, err, logged)
	}
	feed, err = migrated(t.Context(), o, answer(egretsettings.Result{Highest: 3}, context.DeadlineExceeded))
	if err != nil || feed.SettingsSchemaVersion() != 0 || feed.o.Ledger != nil || len(logged) != 2 ||
		!strings.Contains(logged[1], egretsettings.Setting) {
		t.Fatalf("a database that timed out gave %v %v and logged %v", feed, err, logged)
	}
}
