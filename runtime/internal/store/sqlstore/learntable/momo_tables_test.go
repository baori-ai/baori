package learntable_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

func dialectOf(o opened) learntable.Dialect {
	db, tx, q := o.store.TableParts()
	return learntable.Dialect{DB: db, Tx: tx, Q: q}
}

const refundsAgent = "refunds"

func momoEpoch() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

// @obligation AC-77
// @obligation AC-79
// TestTicketsAreKeptOnePerLessonAndShipOnce keeps a ticket, replaces it, marks it shipped twice and finds it by key.
func TestTicketsAreKeptOnePerLessonAndShipOnce(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		o := fresh(t)
		defer o.closer()
		tickets := learntable.Tickets{D: dialectOf(o)}
		ctx, epoch := context.Background(), momoEpoch()
		if _, found, err := tickets.Get(ctx, "t", first); err != nil || found {
			t.Fatalf("an empty table gave %v %v", found, err)
		}
		pending := learning.Ticket{Lesson: first, Connection: "jira", State: learning.TicketPending, Attempts: 1}
		if err := tickets.Save(ctx, "t", pending, epoch); err != nil {
			t.Fatal(err)
		}
		if moved, err := tickets.MarkShipped(ctx, "t", first, epoch); err != nil || moved {
			t.Fatalf("a pending ticket shipped: %v %v", moved, err)
		}
		checkCreatedTicket(ctx, t, tickets, epoch)
		checkShippedOnce(ctx, t, tickets, pending, epoch)
	})
}

func checkCreatedTicket(ctx context.Context, t *testing.T, tickets learntable.Tickets, epoch time.Time) {
	t.Helper()
	created := learning.Ticket{
		Lesson: first, Connection: "jira", Key: "PROJ-8", URL: "https://x/browse/PROJ-8",
		State: learning.TicketCreated, Attempts: 2,
	}
	if err := tickets.Save(ctx, "t", created, epoch); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := tickets.Get(ctx, "t", first); got != created {
		t.Errorf("the ticket is %+v, want %+v", got, created)
	}
	if got, found, _ := tickets.ByKey(ctx, "t", "jira", "PROJ-8"); !found || got.Lesson != first {
		t.Errorf("by key found %+v %v", got, found)
	}
}

func checkShippedOnce(
	ctx context.Context, t *testing.T, tickets learntable.Tickets, pending learning.Ticket, epoch time.Time,
) {
	t.Helper()
	once, _ := tickets.MarkShipped(ctx, "t", first, epoch)
	twice, _ := tickets.MarkShipped(ctx, "t", first, epoch)
	if !once || twice {
		t.Errorf("shipped %v then %v, want true then false", once, twice)
	}
	if err := tickets.Save(ctx, "t", pending, epoch); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := tickets.Get(ctx, "t", first); got.State != learning.TicketShipped {
		t.Errorf("a shipped ticket went back to %s", got.State)
	}
}

// @obligation AC-83
// TestSwitchesPassTheSharedSuite runs the switch rules every Switches keeps: own, else every agent, else off.
func TestSwitchesPassTheSharedSuite(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		o := fresh(t)
		defer o.closer()
		learningtest.Run(t, learningtest.Harness{Switches: func(*testing.T) learning.Switches {
			return learntable.Switches{D: dialectOf(o)}
		}})
	})
}

// @obligation AC-83
// TestTeachingsAreUsedOnce keeps corrections, reads the unused ones oldest first and uses each once.
func TestTeachingsAreUsedOnce(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		o := fresh(t)
		defer o.closer()
		teach := learntable.Teach{D: dialectOf(o)}
		ctx, epoch := context.Background(), momoEpoch()
		later := learntable.Teaching{
			ID: "b", Agent: refundsAgent, Run: "r2", Correction: "two", TaughtBy: "sam", At: epoch.Add(time.Hour),
		}
		sooner := learntable.Teaching{ID: "a", Agent: refundsAgent, Run: "r1", Correction: "one", TaughtBy: "sam", At: epoch}
		for _, c := range []learntable.Teaching{later, sooner} {
			if err := teach.Add(ctx, "t", c); err != nil {
				t.Fatal(err)
			}
		}
		if err := teach.Add(ctx, "t", sooner); err == nil {
			t.Error("a second correction of the same id was kept")
		}
		got, err := teach.Unused(ctx, "t", refundsAgent)
		if err != nil || len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
			t.Fatalf("unused gave %+v %v", got, err)
		}
		checkUsedOnce(ctx, t, teach)
	})
}

func checkUsedOnce(ctx context.Context, t *testing.T, teach learntable.Teach) {
	t.Helper()
	once, _ := teach.Use(ctx, "t", "a")
	twice, _ := teach.Use(ctx, "t", "a")
	if !once || twice {
		t.Errorf("used %v then %v, want true then false", once, twice)
	}
	if left, _ := teach.Unused(ctx, "t", refundsAgent); len(left) != 1 {
		t.Errorf("%d corrections left, want 1", len(left))
	}
}

// @obligation AC-80
// TestTheLedgerReadsTheLessonsOfAWeek keeps lessons through the table and reads those updated inside a span.
func TestTheLedgerReadsTheLessonsOfAWeek(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		o := fresh(t)
		defer o.closer()
		_, tx, q := o.store.TableParts()
		epoch := momoEpoch()
		insert := func(id, state string, at time.Time) {
			err := tx(context.Background(), true, func(t2 *sql.Tx) error {
				_, err := t2.ExecContext(context.Background(), q(`INSERT INTO learning_lessons (tenant, id, agent,
					agent_version, kind, path, text, target, evidence, expects, confidence, fingerprint, state,
					created, updated) VALUES ('t', ?, 'refunds', '1', 'skill', 'ticket', 'x', 'y', '{}', 'works',
					0.5, ?, ?, ?, ?)`), id, id, state, at.UnixNano(), at.UnixNano())
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		insert("in", "applied", epoch.Add(-24*time.Hour))
		insert("out", "refused", epoch.Add(-10*24*time.Hour))
		got, err := learntable.Ledger{D: dialectOf(o)}.Settled(context.Background(), "t", epoch.Add(-7*24*time.Hour), epoch)
		if err != nil || len(got) != 1 || got[0].Lesson != "in" || got[0].State != learning.StateApplied ||
			got[0].Expects != learning.MeasureWorks || got[0].Agent != refundsAgent {
			t.Errorf("the week held %+v %v", got, err)
		}
	})
}

// @obligation AC-88
// TestReportsAreKeptByWeekAndTheNewestComesBack keeps two weeks and reads the newest, beside a scan cursor.
func TestReportsAreKeptByWeekAndTheNewestComesBack(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		o := fresh(t)
		defer o.closer()
		reports := learntable.Reports{D: dialectOf(o)}
		ctx := context.Background()
		if _, found, err := reports.Latest(ctx, "t"); err != nil || found {
			t.Fatalf("an empty shelf gave %v %v", found, err)
		}
		for week, body := range map[string]string{"2026-W46": "old", "2026-W47": "new"} {
			if err := reports.Save(ctx, "t", week, []byte(body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := reports.Save(ctx, "t", "2026-W47", []byte("newer")); err != nil {
			t.Fatal(err)
		}
		if got, found, _ := reports.Latest(ctx, "t"); !found || string(got) != "newer" {
			t.Errorf("the newest report is %q %v", got, found)
		}
		if _, found, _ := reports.Latest(ctx, "other"); found {
			t.Error("a report crossed tenants")
		}
	})
}
