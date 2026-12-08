package egretsettings

import (
	"context"
	"database/sql/driver"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/schema"
)

const (
	lockText      = "pg_advisory_lock("
	unlockText    = "pg_advisory_unlock("
	namespaceText = "pg_namespace"
	tableText     = "to_regclass"
	versionsText  = "from egret_settings.schema_versions"
	checksumText  = "add column if not exists checksum"
	notApplied    = "migration 1 did not apply"
	recordText    = "do update set checksum = excluded.checksum"
)

// settingsServer is a settings database whose schema exists and whose schema_versions holds the given rows.
func settingsServer(versions ...[]driver.Value) *server {
	return &server{rules: []rule{
		{match: namespaceText, rows: [][]driver.Value{{true}}},
		{match: tableText, rows: [][]driver.Value{{true, true}}},
		{match: versionsText, rows: versions},
	}}
}

func at(s *server, text string) int {
	return slices.IndexFunc(s.ran, func(query string) bool { return strings.Contains(query, text) })
}

// @obligation AC-21
// TestAC21OnPostgresTheLockIsTakenAndEachFileAppliesOnceInOneTransaction migrates through the driver boundary: the
// advisory lock is taken first and released last, the file, the checksum column and its version row run between one
// BEGIN and COMMIT, and a second start with the version stored applies nothing.
func TestAC21OnPostgresTheLockIsTakenAndEachFileAppliesOnceInOneTransaction(t *testing.T) {
	file := Bundled()[0]
	for name, s := range map[string]*server{
		"an empty schema_versions": settingsServer(),
		"no schema_versions yet": {rules: []rule{
			{match: namespaceText, rows: [][]driver.Value{{true}}}, {match: tableText, rows: [][]driver.Value{{false, false}}},
		}},
	} {
		result, err := s.open().Migrate(context.Background())
		order := []int{
			at(s, lockText), at(s, beginText), at(s, file.SQL), at(s, checksumText), at(s, recordText),
			at(s, commitText), at(s, unlockText),
		}
		recorded := s.valuesOf(recordText)
		if failed(err != nil, !slices.Equal(result.Applied, []int{1}), result.Highest != 1, slices.Contains(order, -1),
			!slices.IsSorted(order), len(s.commands(lockText)) != 1, len(s.commands(file.SQL)) != 1,
			!slices.Equal(recorded, []any{int64(1), file.Name, file.Checksum})) {
			t.Fatalf("%s gave %+v (%v), ran %v, recorded %v", name, result, err, order, recorded)
		}
	}
	s := settingsServer([]driver.Value{int64(1), file.Checksum})
	result, err := s.open().Migrate(context.Background())
	if failed(err != nil, len(result.Applied) != 0, result.Highest != 1, at(s, beginText) != -1) {
		t.Fatalf("a stored version gave %+v (%v), ran %v", result, err, s.ran)
	}
}

// @obligation AC-35
// TestAC35OnPostgresAChangedOrMissingChecksumRefusesAndANewerStoreStays refuses a stored checksum that differs from
// the file, or a schema_versions with no checksum column yet, and applies nothing to a store newer than this connector.
func TestAC35OnPostgresAChangedOrMissingChecksumRefusesAndANewerStoreStays(t *testing.T) {
	changed := settingsServer([]driver.Value{int64(1), strings.Repeat("0", 64)})
	noColumn := settingsServer([]driver.Value{int64(1), ""})
	noColumn.rules[1].rows = [][]driver.Value{{true, false}}
	for name, s := range map[string]*server{"a changed file": changed, "no checksum column": noColumn} {
		if _, err := s.open().Migrate(context.Background()); !errors.Is(err, ErrChecksum) || at(s, beginText) != -1 {
			t.Errorf("%s gave %v, ran %v", name, err, s.ran)
		}
	}
	if len(noColumn.commands("select version, '' from")) != 1 {
		t.Errorf("a schema_versions with no checksum column was read as %v", noColumn.ran)
	}
	newer := settingsServer([]driver.Value{int64(1), Bundled()[0].Checksum}, []driver.Value{int64(2), "x"})
	result, err := newer.open().Migrate(context.Background())
	if err != nil || result.Highest != 2 || !errors.Is(result.Ahead, schema.ErrAhead) || at(newer, beginText) != -1 {
		t.Fatalf("a newer store gave %+v (%v)", result, err)
	}
}

// @obligation AC-20
// @obligation AC-21
// TestAC21OnPostgresEachFailureRefusesTheStartAndCommitsNothing fails each step in turn: an unreachable database, the
// lock, a missing schema, each read of schema_versions and each step of the transaction. Every one is an error, and
// none commits.
func TestAC21OnPostgresEachFailureRefusesTheStartAndCommitsNothing(t *testing.T) {
	empty := func() *server { return settingsServer() }
	fail := func(match string, rows ...[]driver.Value) *server { return failing(empty, match, rows...) }
	cases := map[string]struct {
		s    *server
		says string
	}{
		"unreachable":           {&server{down: errRefused}, Setting},
		"the lock":              {fail(lockText), "lock could not be taken"},
		"no schema":             {fail(namespaceText, []driver.Value{false}), "does not exist"},
		"the schema read":       {fail(namespaceText), "does not exist"},
		"the table read":        {fail(tableText), refusedText},
		"the versions read":     {fail(versionsText), refusedText},
		"a version not a count": {fail(versionsText, []driver.Value{"x", "y"}), "converting"},
		"BEGIN":                 {fail(beginText), notApplied},
		"the checksum column":   {fail(checksumText), notApplied},
		"the version row":       {fail(recordText), notApplied},
		commitText:              {fail(commitText), notApplied},
	}
	broken := settingsServer()
	broken.broken = errRefused
	cases["broken rows"] = struct {
		s    *server
		says string
	}{broken, refusedText}
	for name, c := range cases {
		_, err := c.s.open().Migrate(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s gave %v", name, err)
		}
		if name != commitText && len(c.s.commands(commitText)) != 0 {
			t.Errorf("%s committed", name)
		}
	}
}
