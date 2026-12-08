// Package egretsettings applies Egret's settings schema, egret_settings, in the customer's own Postgres and keeps the
// audit chain Egret delivers in it (step 8.3, AC-21, AC-35, AC-36).
//
// The migrations are Egret's own files, vendored unchanged from egret/infra/egret-settings/migrations and embedded in
// the binary: SQL never comes over the wire. They run in version order, each once and in one transaction, under an
// advisory lock, as the settings database user named by BAORI_EGRET_SETTINGS_DATABASE_URL with search_path pinned to
// egret_settings. egret_settings.schema_versions records each version with its applied time and the checksum of the
// file that ran. A stored checksum that differs from the embedded file refuses start; a stored version newer than any
// embedded one is never downgraded: nothing is applied and the stored version is what the report carries. Forward
// only: no file is ever undone, and nothing here deletes or truncates an audit record.
//
// Wiring, for cmd/connector serve:
//
//	settings, err := egretsettings.Open(env)   // nil when the setting is unset
//	result, err := settings.Migrate(ctx)       // a checksum mismatch is a start refusal
//	feed := auditfeed.New(auditfeed.Options{Ledger: settings, SchemaVersion: result.Highest, ...})
package egretsettings

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/store/schema"
)

//go:embed migrations/*.sql
var bundled embed.FS

// Schema is the schema the settings live in and the name a version decision names.
const Schema = "egret_settings"

// Migration is one embedded file: its version, its name as Egret records it, its SQL and the SHA-256 of the SQL.
type Migration struct {
	Version  int
	Name     string
	SQL      string
	Checksum string
}

// Applied is one version egret_settings.schema_versions holds, with the checksum recorded for it.
type Applied struct {
	Version  int
	Checksum string
}

// Session is the database under the advisory lock: what it holds and how one migration is applied, in one
// transaction that also records its version and checksum.
type Session interface {
	Applied(ctx context.Context) ([]Applied, error)
	Apply(ctx context.Context, m Migration) error
}

// Locker runs one pass of the runner while it holds the advisory lock, so two runners never apply a file twice.
type Locker interface {
	Locked(ctx context.Context, run func(Session) error) error
}

// Result is what a pass did: the versions it applied in order, the highest version stored after it, and, when the
// store is ahead of this connector, the sentence that says so.
type Result struct {
	Applied []int
	Highest int
	Ahead   error
}

// ErrChecksum marks a stored migration whose checksum differs from the embedded file.
var ErrChecksum = errors.New("an applied egret_settings migration differs from the one this connector carries")

// ChecksumError names the version whose file changed.
type ChecksumError struct{ Version int }

// Error gives the sentence.
func (e *ChecksumError) Error() string {
	return fmt.Sprintf("egret_settings migration %d was applied from a different file than the one this connector "+
		"carries, so the connector will not start; restore the schema or run the connector that applied it", e.Version)
}

// Is matches ErrChecksum.
func (e *ChecksumError) Is(target error) bool { return target == ErrChecksum }

var fileName = regexp.MustCompile(`^([0-9]{4})_([a-z0-9_]+)\.sql$`)

// Bundled gives the embedded migrations in version order.
func Bundled() []Migration {
	entries, _ := bundled.ReadDir("migrations")
	var out []Migration
	for _, entry := range entries {
		match := fileName.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		body, _ := bundled.ReadFile("migrations/" + entry.Name())
		version, _ := strconv.Atoi(match[1])
		sum := sha256.Sum256(body)
		out = append(out, Migration{
			Version: version, Name: match[1] + "_" + match[2], SQL: string(body), Checksum: hex.EncodeToString(sum[:]),
		})
	}
	slices.SortFunc(out, func(a, b Migration) int { return a.Version - b.Version })
	return out
}

// Run applies, under the lock, every bundled migration the store does not hold yet, in version order. Every stored
// checksum is checked first: a mismatch refuses with a ChecksumError and applies nothing. A store ahead of the newest
// bundled version applies nothing and is never downgraded; Result.Ahead says so and Result.Highest is its version.
func Run(ctx context.Context, locker Locker, migrations []Migration) (Result, error) {
	var result Result
	err := locker.Locked(ctx, func(session Session) error {
		stored, err := session.Applied(ctx)
		if err != nil {
			return err
		}
		held, err := checked(stored, migrations)
		if err != nil {
			return err
		}
		result.Highest = highest(held)
		action, ahead := schema.Decide(Schema, result.Highest, newest(migrations))
		result.Ahead = ahead
		if ahead == nil && action != schema.Start {
			return forward(ctx, session, migrations, held, &result)
		}
		return nil
	})
	return result, err
}

// checked gives the versions stored, refusing the first whose checksum differs from the bundled file.
func checked(stored []Applied, migrations []Migration) (map[int]bool, error) {
	held := map[int]bool{}
	for _, applied := range stored {
		held[applied.Version] = true
		if m, ok := bundledAt(migrations, applied.Version); ok && m.Checksum != applied.Checksum {
			return nil, &ChecksumError{Version: applied.Version}
		}
	}
	return held, nil
}

// forward applies each bundled file not held yet, in version order, stopping at the first that fails.
func forward(ctx context.Context, session Session, migrations []Migration, held map[int]bool, result *Result) error {
	for _, m := range migrations {
		if held[m.Version] {
			continue
		}
		if err := session.Apply(ctx, m); err != nil {
			return fmt.Errorf("egret_settings migration %d did not apply and was rolled back: %w", m.Version, err)
		}
		result.Applied = append(result.Applied, m.Version)
		result.Highest = max(result.Highest, m.Version)
	}
	return nil
}

func highest(held map[int]bool) int {
	top := 0
	for version := range held {
		top = max(top, version)
	}
	return top
}

func bundledAt(migrations []Migration, version int) (Migration, bool) {
	for _, m := range migrations {
		if m.Version == version {
			return m, true
		}
	}
	return Migration{}, false
}

func newest(migrations []Migration) int {
	top := 0
	for _, m := range migrations {
		top = max(top, m.Version)
	}
	return top
}
