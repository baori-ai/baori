package auditfeed

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/egretsettings"
)

// KeptFile is the file under the connector's folder the last audit answer is kept in, so a restart sends it again.
const KeptFile = "audit-confirmation.json"

// MigrateWithin bounds how long the start waits for the settings database, connection included.
const MigrateWithin = 10 * time.Second

// Start is how the connector builds its feed as it starts, before any settings apply: it opens the settings database
// (none when egretsettings.Setting is unset), applies the bundled egret_settings migrations within MigrateWithin, and
// builds the feed over it with the answer kept in the connector's folder and the company this connector serves (empty
// takes the kept answer's). A value that is not a Postgres address, or a migration whose file changed, stops the
// start with a sentence naming the setting or the version. A settings database that cannot be reached or migrated
// does not stop the connector: one line naming the setting, never its value, is logged, the feed keeps nothing and
// reports no settings_schema_version, sync and the sleep notice go on, and the next start tries again. A store newer
// than this connector is only logged and its highest version reported. With no settings database a delivered batch
// is logged as not kept (egretsettings.ErrNotSet) and nothing is confirmed.
func Start(ctx context.Context, env func(string) string, dir, company string,
	logf func(format string, args ...any),
) (*Feed, error) {
	db, err := egretsettings.Open(env)
	if err != nil {
		return nil, err
	}
	o := Options{Ledger: db, Keeper: File{Path: filepath.Join(dir, KeptFile)}, Company: company, Logf: logf}
	return migrated(ctx, o, db.Migrate)
}

// migrated runs the migrations within MigrateWithin and builds the feed as Start says.
func migrated(ctx context.Context, o Options, migrate func(context.Context) (egretsettings.Result, error),
) (*Feed, error) {
	within, cancel := context.WithTimeout(ctx, MigrateWithin)
	defer cancel()
	result, err := migrate(within)
	switch {
	case errors.Is(err, egretsettings.ErrChecksum):
		return nil, err
	case err != nil:
		o.Ledger = nil
		say(o.Logf, "the egret_settings migrations did not run over %s, so no audit batch is kept until the next start",
			egretsettings.Setting)
	case result.Ahead != nil:
		say(o.Logf, "%v", result.Ahead)
	}
	if err == nil {
		o.SchemaVersion = result.Highest
	}
	return New(o), nil
}

func say(logf func(format string, args ...any), format string, args ...any) {
	if logf != nil {
		logf(format, args...)
	}
}
