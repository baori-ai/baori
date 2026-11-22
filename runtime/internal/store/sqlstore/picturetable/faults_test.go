package picturetable_test

import (
	"context"
	"database/sql"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
)

const (
	tenant     = "acme"
	toolStripe = "stripe"
	stateNew   = "new"
)

func happening(source string, keys ...brain.Key) brain.Happening {
	return brain.Happening{
		Tool: toolStripe, SourceID: source, At: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC), FromKind: brain.FromTool,
		What: "signed-up", Touches: []brain.Touch{{
			Kind: "signup", Keys: keys, State: stateNew, Holder: &brain.Holder{Kind: brain.HolderAgent, Name: "onboarding"},
		}},
	}
}

func customer(id string) brain.Key {
	return brain.Key{Tool: toolStripe, Name: "customer", Value: id}
}

func email(value string) brain.Key {
	return brain.Key{Tool: toolStripe, Name: "email", Value: value, Personal: true}
}

func filedOK(t *testing.T, table *picturetable.Table, h brain.Happening) brain.Filed {
	t.Helper()
	filed, err := table.File(context.Background(), tenant, h)
	if err != nil {
		t.Fatal(err)
	}
	return filed
}

func broken(db *sql.DB, fragment string) picturetable.Dialect {
	d := dialect(db)
	d.Q = func(query string) string {
		if strings.Contains(query, fragment) {
			return "THIS IS NOT SQL"
		}
		return query
	}
	return d
}

type step func(t *testing.T, table *picturetable.Table) error

func fileOf(h brain.Happening) step {
	return func(_ *testing.T, table *picturetable.Table) error {
		_, err := table.File(context.Background(), tenant, h)
		return err
	}
}

func prepared(t *testing.T) (*sql.DB, *picturetable.Table, string) {
	t.Helper()
	db := rawDB(t)
	table := picturetable.New(dialect(db), braintest.Settings(), nil, counting())
	first := filedOK(t, table, happening("evt_1", customer("cus_1"), email("e-1")))
	filedOK(t, table, happening("evt_2", customer("cus_2")))
	waiting := []brain.Happening{happening("evt_q", customer("cus_q"))}
	if _, err := table.Queue(context.Background(), tenant, waiting); err != nil {
		t.Fatal(err)
	}
	return db, table, first.Things[0]
}

type fault struct {
	fragment string
	run      func(id string) step
}

func reading(call func(context.Context, *picturetable.Table, string) error) func(string) step {
	return func(id string) step {
		return func(_ *testing.T, p *picturetable.Table) error { return call(context.Background(), p, id) }
	}
}

func thingFaults() map[string]fault {
	thing := reading(func(ctx context.Context, p *picturetable.Table, id string) error {
		_, _, err := p.Thing(ctx, tenant, id)
		return err
	})
	list := reading(func(ctx context.Context, p *picturetable.Table, _ string) error {
		_, _, err := p.Things(ctx, tenant, brain.Query{})
		return err
	})
	return map[string]fault{
		"the keys of a thing":        {"FROM brain_keys\n\t\tWHERE tenant = ? AND thing IN", thing},
		"the links of a thing":       {"FROM brain_links", thing},
		"a thing":                    {"FROM brain_things WHERE tenant = ? AND id = ?", thing},
		"a list of things":           {"ORDER BY id LIMIT", list},
		"the keys of a listed thing": {"thing IN", list},
	}
}

func fileFaults() map[string]fault {
	one := func(h brain.Happening) func(string) step { return func(string) step { return fileOf(h) } }
	known := happening("evt_n", customer("cus_1"))
	fresh := happening("evt_n", customer("cus_new"))
	both := happening("evt_n", customer("cus_1"), customer("cus_2"))
	return map[string]fault{
		"finding by a key":          {"SELECT DISTINCT k.thing", one(known)},
		"keeping a key":             {"INSERT INTO brain_keys", one(fresh)},
		"marking a personal key":    {"SET data_class", one(happening("evt_n", customer("cus_new"), email("e-2")))},
		"making a thing":            {"INSERT INTO brain_things", one(fresh)},
		"reading a thing to change": {"FROM brain_things WHERE tenant = ? AND id = ?", one(known)},
		"changing a thing":          {"UPDATE brain_things SET state", one(known)},
		"linking two things":        {"INSERT INTO brain_links", one(both)},
		"flagging a join":           {"'join'", one(both)},
		"looking for a filing":      {"SELECT id FROM brain_happenings", one(happening("evt_1"))},
		"what a filing touched":     {"SELECT thing FROM brain_touches", one(happening("evt_1"))},
		"clearing a duplicate":      {"DELETE FROM brain_waiting", one(happening("evt_1"))},
		"recording a happening":     {"INSERT INTO brain_happenings", one(happening("evt_n"))},
		"recording a touch":         {"INSERT INTO brain_touches", one(fresh)},
		"counting no agent":         {"INSERT INTO brain_unhandled", one(fresh)},
	}
}

func queueFaults(now time.Time) map[string]fault {
	ctx := context.Background()
	call := func(run func(*picturetable.Table) error) func(string) step {
		return func(string) step { return func(_ *testing.T, p *picturetable.Table) error { return run(p) } }
	}
	return map[string]fault{
		"queueing": {"parked) SELECT", call(func(p *picturetable.Table) error {
			_, err := p.Queue(ctx, tenant, []brain.Happening{happening("evt_z")})
			return err
		})},
		"taking": {"ORDER BY queued", call(func(p *picturetable.Table) error {
			_, _, err := p.Take(ctx, tenant, "", 0)
			return err
		})},
		"parking": {"DO UPDATE SET parked", call(func(p *picturetable.Table) error {
			return p.Park(ctx, tenant, happening("evt_q"), nil)
		})},
		"reading unhandled": {"FROM brain_unhandled WHERE", call(func(p *picturetable.Table) error {
			_, err := p.Unhandled(ctx, tenant)
			return err
		})},
		"sweeping touches": {"DELETE FROM brain_touches", call(func(p *picturetable.Table) error {
			_, err := p.Sweep(ctx, tenant, now)
			return err
		})},
		"sweeping happenings": {"DELETE FROM brain_happenings", call(func(p *picturetable.Table) error {
			_, err := p.Sweep(ctx, tenant, now)
			return err
		})},
	}
}

func measureFaults(now time.Time) map[string]fault {
	ctx := context.Background()
	stuck := func(p *picturetable.Table) error { _, err := p.Stuck(ctx, tenant, now); return err }
	measured := func(p *picturetable.Table) error { _, err := p.Measures(ctx, tenant, now); return err }
	flag := func(p *picturetable.Table) error { _, err := p.FlagStuck(ctx, tenant, "id-1", now, now); return err }
	call := func(run func(*picturetable.Table) error) func(string) step {
		return func(string) step { return func(_ *testing.T, p *picturetable.Table) error { return run(p) } }
	}
	return map[string]fault{
		"reading stuck things":     {"ORDER BY since, id", call(stuck)},
		"the keys of stuck things": {"thing IN", call(stuck)},
		"flagging a stuck thing":   {"'stuck'", call(flag)},
		"measuring things":         {"GROUP BY grp", call(measured)},
		"measuring stuck":          {"SELECT COUNT(*) FROM brain_things", call(measured)},
		"measuring no agent":       {"SUM(count)", call(measured)},
		"measuring queued":         {"parked = 0", call(measured)},
		"measuring joins":          {"COUNT(DISTINCT", call(measured)},
	}
}

// @obligation AC-90
// TestEveryStatementOfThePictureReportsItsFailure breaks each statement in turn and finds the call that runs it
// reporting the failure, never swallowing it.
func TestEveryStatementOfThePictureReportsItsFailure(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	all := map[string]fault{}
	for _, group := range []map[string]fault{thingFaults(), fileFaults(), queueFaults(now), measureFaults(now)} {
		maps.Copy(all, group)
	}
	for name, c := range all {
		t.Run(name, func(t *testing.T) {
			db, _, id := prepared(t)
			table := picturetable.New(broken(db, c.fragment), braintest.Settings(), nil, counting())
			if err := c.run(id)(t, table); err == nil {
				t.Errorf("breaking %q went unreported", c.fragment)
			}
		})
	}
}
