// How a happening's keys find the things it touches (any key of the kind's match keys, across tools), how a thing is
// made, changed and linked, the flags for a person, the stuck rule's read over the held-things index, the measures,
// the count of happenings no agent handles and the sweep that follows the run record retention.
package picturetable

import (
	"context"
	"database/sql"
	"slices"
	"sort"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

func (t *Table) matchNames(touch brain.Touch) []string {
	if names := t.settings.Kinds[touch.Kind].Match; len(names) > 0 {
		return names
	}
	names := []string{}
	for _, key := range touch.Keys {
		names = append(names, key.Name)
	}
	return names
}

func (t *Table) find(ctx context.Context, q queryer, tenant string, touch brain.Touch) ([]string, error) {
	names, found := t.matchNames(touch), []string{}
	for _, key := range touch.Keys {
		if !slices.Contains(names, key.Name) {
			continue
		}
		rows, err := q.QueryContext(ctx, t.d.Q(`SELECT DISTINCT k.thing FROM brain_keys k
			JOIN brain_things th ON th.tenant = k.tenant AND th.id = k.thing
			WHERE k.tenant = ? AND k.name = ? AND k.value = ? AND th.kind = ?`), tenant, key.Name, key.Value, touch.Kind)
		if err != nil {
			return nil, failed("finding a thing by a key", err)
		}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				break
			}
			if !slices.Contains(found, id) {
				found = append(found, id)
			}
		}
		if err = closed(rows, err); err != nil {
			return nil, failed("finding a thing by a key", err)
		}
	}
	sort.Strings(found)
	return found, nil
}

func (t *Table) addKeys(ctx context.Context, q queryer, tenant, id string, keys []brain.Key) error {
	for _, key := range keys {
		personal := 0
		if key.Personal {
			personal = 1
		}
		_, err := q.ExecContext(ctx, t.d.Q(`INSERT INTO brain_keys (tenant, tool, name, value, personal, thing)
			SELECT ?, ?, ?, ?, CAST(? AS INTEGER), ? WHERE NOT EXISTS (SELECT 1 FROM brain_keys WHERE tenant = ? AND name = ? AND
			value = ? AND thing = ?) ON CONFLICT DO NOTHING`), tenant, key.Tool, key.Name, key.Value, personal, id, tenant,
			key.Name, key.Value, id)
		if err == nil && key.Personal {
			_, err = q.ExecContext(ctx, t.d.Q(`UPDATE brain_things SET data_class = ? WHERE tenant = ? AND id = ?
				AND data_class IN ('public', 'internal')`), brain.ClassPersonal, tenant, id)
		}
		if err != nil {
			return failed("keeping a key", err)
		}
	}
	return nil
}

func holderOf(touch brain.Touch) brain.Holder {
	if touch.Holder == nil || touch.Holder.Kind == brain.HolderNobody {
		return brain.Holder{Kind: brain.HolderNobody}
	}
	return *touch.Holder
}

func (t *Table) create(ctx context.Context, q queryer, tenant string, when time.Time,
	touch brain.Touch,
) (string, error) {
	kind, id := t.settings.Kinds[touch.Kind], t.newID()
	state := touch.State
	if state == "" {
		state = kind.States[0]
	}
	holder := holderOf(touch)
	_, err := q.ExecContext(ctx, t.d.Q(`INSERT INTO brain_things (tenant, id, grp, kind, state, holder_kind, holder,
		since, next, floor, data_class, updated) VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', '', ?, ?)`), tenant, id,
		string(kind.Group), touch.Kind, state, holder.Kind, holder.Name, nanos(when), brain.ClassInternal, nanos(when))
	if err != nil {
		return "", failed("making a thing", err)
	}
	return id, t.addKeys(ctx, q, tenant, id, touch.Keys)
}

func (t *Table) update(ctx context.Context, q queryer, tenant, id string, when time.Time, touch brain.Touch) error {
	current, err := scanThing(q.QueryRowContext(ctx, t.d.Q(`SELECT `+thingColumns+
		` FROM brain_things WHERE tenant = ? AND id = ?`), tenant, id))
	if err != nil {
		return failed("reading a thing to change", err)
	}
	if err = t.addKeys(ctx, q, tenant, id, touch.Keys); err != nil || when.Before(current.Updated) {
		return err
	}
	state, holder, since := current.State, current.Holder, current.Since
	if touch.State != "" {
		state = touch.State
	}
	if touch.Holder != nil && holderOf(touch) != holder {
		holder, since = holderOf(touch), when
	}
	_, err = q.ExecContext(ctx, t.d.Q(`UPDATE brain_things SET state = ?, holder_kind = ?, holder = ?, since = ?,
		updated = ? WHERE tenant = ? AND id = ?`), state, holder.Kind, holder.Name, nanos(since), nanos(when), tenant, id)
	return failed("changing a thing", err)
}

func (t *Table) link(ctx context.Context, q queryer, tenant, first, other string, at int64) (bool, error) {
	linked := false
	for _, pair := range [][2]string{{first, other}, {other, first}} {
		done, err := q.ExecContext(ctx, t.d.Q(`INSERT INTO brain_links (tenant, from_thing, to_thing, rel, flagged, at)
			VALUES (?, ?, ?, 'same-as', 1, ?) ON CONFLICT DO NOTHING`), tenant, pair[0], pair[1], at)
		if err != nil {
			return false, failed("linking two things", err)
		}
		added, _ := done.RowsAffected()
		if linked = linked || added == 1; added == 1 {
			_, err = q.ExecContext(ctx, t.d.Q(`INSERT INTO brain_flags (tenant, thing, reason, since_at, other, at)
				VALUES (?, ?, 'join', ?, ?, ?) ON CONFLICT DO NOTHING`), tenant, pair[0], at, pair[1], at)
		}
		if err != nil {
			return false, failed("flagging a join", err)
		}
	}
	return linked, nil
}

// FlagStuck flags a stuck thing for a person once per since value, and says whether this call flagged it.
func (t *Table) FlagStuck(ctx context.Context, tenant, thing string, since, at time.Time) (bool, error) {
	done, err := t.d.DB.ExecContext(ctx, t.d.Q(`INSERT INTO brain_flags (tenant, thing, reason, since_at, other, at)
		VALUES (?, ?, 'stuck', ?, NULL, ?) ON CONFLICT DO NOTHING`), tenant, thing, nanos(since), nanos(at))
	if err != nil {
		return false, failed("flagging a stuck thing", err)
	}
	added, _ := done.RowsAffected()
	return added == 1, nil
}

func (t *Table) kinds() []string {
	names := make([]string, 0, len(t.settings.Kinds))
	for name := range t.settings.Kinds {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

const heldBefore = ` FROM brain_things WHERE tenant = ? AND kind = ? AND holder_kind <> 'nobody' AND since <= ?`

// Stuck gives every held thing waiting at least its kind's stuck age at now, kind by kind over the stuck index.
func (t *Table) Stuck(ctx context.Context, tenant string, now time.Time) ([]brain.Stuck, error) {
	stuck := []brain.Stuck{}
	for _, kind := range t.kinds() {
		rows, err := t.d.DB.QueryContext(ctx, t.d.Q(`SELECT `+thingColumns+heldBefore+` ORDER BY since, id`), tenant, kind,
			nanos(now.Add(-t.settings.StuckAfter(kind))))
		if err != nil {
			return nil, failed("reading stuck things", err)
		}
		things := []brain.Thing{}
		for rows.Next() {
			var thing brain.Thing
			if thing, err = scanThing(rows); err != nil {
				break
			}
			things = append(things, thing)
		}
		if err = closed(rows, err); err == nil {
			err = t.attach(ctx, t.d.DB, tenant, things)
		}
		if err != nil {
			return nil, failed("reading stuck things", err)
		}
		for _, thing := range things {
			stuck = append(stuck, brain.Stuck{Thing: thing, Days: int(now.Sub(thing.Since) / (24 * time.Hour))})
		}
	}
	return stuck, nil
}

func (t *Table) count(ctx context.Context, query string, args ...any) (int, error) {
	var n sql.NullInt64
	err := t.d.DB.QueryRowContext(ctx, t.d.Q(query), args...).Scan(&n)
	return int(n.Int64), failed("counting", err)
}

// Measures gives the picture in counts: things by group, by kind and state, stuck, unhandled, queued and join flags.
func (t *Table) Measures(ctx context.Context, tenant string, now time.Time) (brain.Measures, error) {
	m := brain.Measures{ByGroup: map[brain.Group]int{}, ByKindState: map[string]map[string]int{}}
	rows, err := t.d.DB.QueryContext(ctx, t.d.Q(`SELECT grp, kind, state, COUNT(*) FROM brain_things
		WHERE tenant = ? GROUP BY grp, kind, state`), tenant)
	if err != nil {
		return m, failed("measuring things", err)
	}
	for rows.Next() {
		var group, kind, state string
		var n int
		if err = rows.Scan(&group, &kind, &state, &n); err != nil {
			break
		}
		if m.ByKindState[kind] == nil {
			m.ByKindState[kind] = map[string]int{}
		}
		m.ByGroup[brain.Group(group)] += n
		m.ByKindState[kind][state] += n
	}
	if err = closed(rows, err); err != nil {
		return m, failed("measuring things", err)
	}
	for _, kind := range t.kinds() {
		n, err := t.count(ctx, `SELECT COUNT(*)`+heldBefore, tenant, kind, nanos(now.Add(-t.settings.StuckAfter(kind))))
		if err != nil {
			return m, err
		}
		m.Stuck += n
	}
	if m.Unhandled, err = t.count(ctx, `SELECT SUM(count) FROM brain_unhandled WHERE tenant = ?`,
		tenant); err != nil {
		return m, err
	}
	if m.Queued, err = t.count(ctx, `SELECT COUNT(*) FROM brain_waiting WHERE tenant = ? AND parked = 0`,
		tenant); err != nil {
		return m, err
	}
	m.JoinFlags, err = t.count(ctx, `SELECT COUNT(DISTINCT thing) FROM brain_flags
		WHERE tenant = ? AND reason = 'join'`, tenant)
	return m, err
}

// Unhandled gives the happenings no agent handles, counted by kind and what.
func (t *Table) Unhandled(ctx context.Context, tenant string) ([]brain.Unhandled, error) {
	rows, err := t.d.DB.QueryContext(ctx, t.d.Q(`SELECT kind, what, count FROM brain_unhandled WHERE tenant = ?
		ORDER BY kind, what`), tenant)
	if err != nil {
		return nil, failed("reading unhandled happenings", err)
	}
	counted := []brain.Unhandled{}
	for rows.Next() {
		var u brain.Unhandled
		if err = rows.Scan(&u.Kind, &u.What, &u.Count); err != nil {
			break
		}
		counted = append(counted, u)
	}
	return counted, failed("reading unhandled happenings", closed(rows, err))
}

// Sweep forgets the happenings before a time and their touches, keeping the things, and says how many it forgot.
func (t *Table) Sweep(ctx context.Context, tenant string, before time.Time) (int, error) {
	swept := 0
	err := t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, t.d.Q(`DELETE FROM brain_touches WHERE tenant = ? AND happening IN
			(SELECT id FROM brain_happenings WHERE tenant = ? AND at < ?)`), tenant, tenant, nanos(before))
		if err != nil {
			return failed("sweeping touches", err)
		}
		done, err := tx.ExecContext(ctx, t.d.Q(`DELETE FROM brain_happenings WHERE tenant = ? AND at < ?`), tenant,
			nanos(before))
		if err != nil {
			return failed("sweeping happenings", err)
		}
		count, _ := done.RowsAffected()
		swept = int(count)
		return nil
	})
	return swept, err
}
