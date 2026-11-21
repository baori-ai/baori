package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// ErrNotAdditive refuses a migration step that would break the release still running: dropping, renaming or
// changing what an older release reads.
var ErrNotAdditive = errors.New("server driver: a migration step is not additive")

var breaking = regexp.MustCompile(`(?i)\b(DROP|RENAME|TRUNCATE|DELETE\s+FROM|ALTER\s+COLUMN|MODIFY\s+COLUMN)\b`)

// Additive refuses any step that drops, renames, truncates, deletes or changes a column, so a kept older release
// still reads the run database after the migration.
func Additive(steps [][]string) error {
	for version, step := range steps {
		for _, statement := range step {
			if breaking.MatchString(statement) {
				return fmt.Errorf("%w: schema version %d has %q", ErrNotAdditive, version+1, statement)
			}
		}
	}
	return nil
}

// SQLMigrator moves a run database forward through the store's own migration, after checking every step is
// additive.
type SQLMigrator struct {
	DB    *sql.DB
	Name  string
	Steps func(digest string) ([][]string, error)
}

// Migrate checks and runs the steps the release at digest needs.
func (m SQLMigrator) Migrate(ctx context.Context, _ drivers.EnvironmentRef, digest string) error {
	steps, err := m.Steps(digest)
	if err != nil {
		return err
	}
	if err := Additive(steps); err != nil {
		return err
	}
	_, err = sqlstore.New(ctx, m.DB, m.Name, sqlstore.Dialect{Steps: steps})
	return err
}
