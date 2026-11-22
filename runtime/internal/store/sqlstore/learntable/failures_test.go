package learntable_test

import (
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

func closedDialect(t *testing.T) learntable.Dialect {
	t.Helper()
	o := freshEmbedded(t)
	d := dialectOf(o)
	o.closer()
	return d
}

func refused(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s on a closed store gave no error", what)
	}
}

// TestEveryTableReadAndWriteFailsOnAClosedStore holds every reader and writer of the version 14 tables to an error,
// never an empty answer, when the store cannot be reached.
func TestEveryTableReadAndWriteFailsOnAClosedStore(t *testing.T) {
	d, ctx, at := closedDialect(t), context.Background(), momoEpoch()
	_, err := learntable.Cases{D: d}.Cases(ctx, "t", refundsAgent, "recent", 5)
	refused(t, "reading cases", err)
	_, err = learntable.Ledger{D: d}.Settled(ctx, "t", at, at)
	refused(t, "reading the ledger", err)
	refused(t, "saving a report", learntable.Reports{D: d}.Save(ctx, "t", "2026-W47", []byte(`{}`)))
	_, _, err = learntable.Reports{D: d}.Latest(ctx, "t")
	refused(t, "reading the newest report", err)
	_, err = learntable.Switches{D: d}.Get(ctx, "t", refundsAgent)
	refused(t, "reading a switch", err)
	refused(t, "keeping a switch", learntable.Switches{D: d}.Set(ctx, "t", learning.Switch{Agent: refundsAgent, At: at}))
	_, err = learntable.Teach{D: d}.Unused(ctx, "t", refundsAgent)
	refused(t, "reading corrections", err)
	_, err = learntable.Teach{D: d}.Use(ctx, "t", "a")
	refused(t, "using a correction", err)
	refused(t, "keeping a ticket", learntable.Tickets{D: d}.Save(ctx, "t", learning.Ticket{Lesson: first}, at))
	_, _, err = learntable.Tickets{D: d}.Get(ctx, "t", first)
	refused(t, "reading a ticket", err)
	_, err = learntable.Tickets{D: d}.MarkShipped(ctx, "t", first, at)
	refused(t, "shipping a ticket", err)
	lessons := learntable.NewLessons(d)
	_, err = lessons.SetState(ctx, "t", first, learning.StateWaiting, learning.StateApproved)
	refused(t, "moving a lesson", err)
	_, err = lessons.Fleet(ctx, "t", "2026-W40")
	refused(t, "reading the fleet", err)
	refused(t, "saving numbers", lessons.SaveNumbers(ctx, "t", learning.Numbers{Agent: refundsAgent}))
}

// TestALessonThatCannotBeWrittenIsRefusedBeforeTheStore refuses evidence or a proof that is not JSON before a row is
// written.
func TestALessonThatCannotBeWrittenIsRefusedBeforeTheStore(t *testing.T) {
	o := freshEmbedded(t)
	defer o.closer()
	lessons, ctx := lessonsOf(o), context.Background()
	bad := learning.Lesson{ID: first, Agent: refundsAgent, Evidence: learning.Evidence{
		Data: map[string]float64{"handOvers": math.NaN()},
	}}
	if err := lessons.Save(ctx, "t", bad); err == nil {
		t.Error("evidence that is not JSON was saved")
	}
	broken := learning.Lesson{ID: first, Agent: refundsAgent, Proof: &learning.Proof{
		Exposing: []learning.CaseResult{{Run: "r", Before: json.RawMessage("{")}},
	}}
	if err := lessons.Save(ctx, "t", broken); err == nil {
		t.Error("a proof that is not JSON was saved")
	}
}
