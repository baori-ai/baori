package phasehwire

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/shadow"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// The names subject:show and subject:erase give the two version 14 parts this package adds.
const (
	CasesPart   = "learning cases"
	PicturePart = "brain picture"
)

// CasePart is the kept learning cases as one more place a person's data lives: a case kept for the subject, and a case
// whose input, tool answers or output carry the asked id, since a case keeps a run's content as it was.
type CasePart struct {
	D learntable.Dialect
}

var _ hooks.SubjectPart = CasePart{}

// Name names the part.
func (CasePart) Name() string { return CasesPart }

// Show lists the subject's kept cases by agent, run and sort, never their input or answers.
func (p CasePart) Show(ctx context.Context, tenant, kind, digest string) ([]map[string]any, error) {
	where, args := caseWhere(ctx, tenant, kind, digest)
	rows, err := p.D.DB.QueryContext(ctx, p.D.Q(`SELECT agent, run, sort FROM learning_cases WHERE `+where+
		` ORDER BY agent, run, sort`), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	shown := []map[string]any{}
	for rows.Next() {
		var agent, run, sort string
		if err := rows.Scan(&agent, &run, &sort); err != nil {
			return nil, err
		}
		shown = append(shown, map[string]any{"agent": agent, "run": run, "sort": sort})
	}
	return shown, rows.Err()
}

func caseWhere(ctx context.Context, tenant, kind, digest string) (string, []any) {
	where, args := `tenant = ? AND (subject_kind = ? AND subject_digest = ?`, []any{tenant, kind, digest}
	if id, asked := subjects.AskedID(ctx); asked {
		like := "%" + id + "%"
		where += ` OR input LIKE ? OR answers LIKE ? OR output LIKE ?`
		args = append(args, like, like, like)
	}
	return where + `)`, args
}

// Erase forgets the subject's kept cases.
func (p CasePart) Erase(ctx context.Context, tenant, kind, digest string) (int, error) {
	removed := 0
	err := p.D.Tx(ctx, true, func(tx *sql.Tx) error {
		where, args := caseWhere(ctx, tenant, kind, digest)
		done, err := tx.ExecContext(ctx, p.D.Q(`DELETE FROM learning_cases WHERE `+where), args...)
		if err != nil {
			return err
		}
		count, err := done.RowsAffected()
		removed = int(count)
		return err
	})
	return removed, err
}

// BrainPart is the Brain picture as one more place a person's data lives. Its personal key values are digests under
// the tenant's own key, so it finds the person by the asked id (subjects.AskedID) under the subject's kind and every
// personal key name of brain.json, and forgets the things holding those keys with their keys, links, flags, the
// happenings that touched them and every queued happening that carries one of the digests.
type BrainPart struct {
	D        learntable.Dialect
	Keys     *picture.Keyring
	Settings brain.Settings
}

var _ hooks.SubjectPart = BrainPart{}

// Name names the part.
func (BrainPart) Name() string { return PicturePart }

func (p BrainPart) digests(ctx context.Context, tenant, kind string) (map[string]string, error) {
	id, asked := subjects.AskedID(ctx)
	found := map[string]string{}
	if !asked {
		return found, nil
	}
	names := []string{kind}
	for _, settings := range p.Settings.Kinds {
		names = append(names, settings.Personal...)
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		digest, err := p.Keys.Digest(ctx, tenant, name, id)
		if err != nil {
			return nil, err
		}
		found[name] = digest
	}
	return found, nil
}

func (p BrainPart) things(ctx context.Context, q querier, tenant string, digests map[string]string) ([]string, error) {
	things := []string{}
	for name, digest := range digests {
		rows, err := q.QueryContext(ctx, p.D.Q(`SELECT DISTINCT thing FROM brain_keys WHERE tenant = ? AND name = ? AND
			value = ?`), tenant, name, digest)
		if err != nil {
			return nil, err
		}
		things, err = appendStrings(rows, things)
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(things)
	return slices.Compact(things), nil
}

// Show lists the things that hold the person's keys by id, group and kind, never a key value.
func (p BrainPart) Show(ctx context.Context, tenant, kind, _ string) ([]map[string]any, error) {
	digests, err := p.digests(ctx, tenant, kind)
	if err != nil {
		return nil, err
	}
	things, err := p.things(ctx, p.D.DB, tenant, digests)
	if err != nil {
		return nil, err
	}
	shown := []map[string]any{}
	for _, thing := range things {
		var group, thingKind string
		err := p.D.DB.QueryRowContext(ctx, p.D.Q(`SELECT grp, kind FROM brain_things WHERE tenant = ? AND id = ?`),
			tenant, thing).Scan(&group, &thingKind)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		shown = append(shown, map[string]any{"thing": thing, "group": group, "kind": thingKind})
	}
	return shown, nil
}

// Erase forgets every row of the picture that holds the person.
func (p BrainPart) Erase(ctx context.Context, tenant, kind, _ string) (int, error) {
	digests, err := p.digests(ctx, tenant, kind)
	if err != nil || len(digests) == 0 {
		return 0, err
	}
	removed := 0
	err = p.D.Tx(ctx, true, func(tx *sql.Tx) error {
		removed = 0
		things, err := p.things(ctx, tx, tenant, digests)
		if err != nil {
			return err
		}
		e := eraser{ctx: ctx, tx: tx, q: p.D.Q, tenant: tenant}
		for _, digest := range digests {
			e.run(`DELETE FROM brain_waiting WHERE tenant = ? AND body LIKE ?`, "%"+digest+"%")
		}
		for _, thing := range things {
			e.forgetThing(thing)
		}
		removed = e.removed
		return e.err
	})
	return removed, err
}

// The server file stores the guard registers with every subject show and erase (I32, FR-49), and the setting that
// says how long the operator's backups keep data.
const (
	RunLogsPart       = "run logs"
	runLogSetting     = "BAORI_RUN_LOG_DIR"
	backupHoldSetting = "BAORI_BACKUP_HOLD_DAYS"
)

// backupHolder is registered once per process, so a guard wired again lists its backups once.
var backupOnce sync.Once //nolint:gochecknoglobals // one registration per process, as subjects.Register keeps

// RegisterServerStores registers the server's own file stores with the subject erase: the run logs under
// BAORI_RUN_LOG_DIR, the shadow answers under BAORI_SHADOW_DIR (even with shadow mode off, so answers kept earlier
// stay erasable), and, with BAORI_BACKUP_HOLD_DAYS set, the backups as a copy every receipt lists with its date.
// It gives the names of the parts it registered.
func RegisterServerStores(env func(string) string) []string {
	var named []string
	if dir := env(runLogSetting); dir != "" {
		subjects.Register(subjects.FilesPart{PartName: RunLogsPart, Dir: dir})
		named = append(named, RunLogsPart)
	}
	if dir := env(shadow.DirSetting); dir != "" {
		subjects.Register(shadow.Part(dir))
		named = append(named, shadow.PartName)
	}
	days, err := strconv.Atoi(env(backupHoldSetting))
	if err == nil && days > 0 && days <= 3650 {
		backupOnce.Do(func() { subjects.RegisterHolder(backupHolder{days: days}) })
	}
	return named
}

// backupHolder lists the operator's backups as a copy that still holds an erased subject for its days.
type backupHolder struct{ days int }

func (b backupHolder) Held(_ context.Context, at time.Time) ([]contract.EraseReceiptHeldCopyDef, error) {
	until := contract.UtcTime(at.UTC().AddDate(0, 0, b.days).Format(time.RFC3339))
	return []contract.EraseReceiptHeldCopyDef{{Where: "backup", Until: until}}, nil
}
