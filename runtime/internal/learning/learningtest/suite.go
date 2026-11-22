package learningtest

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Harness makes each store under test, empty. A nil maker skips its checks.
type Harness struct {
	Lessons  func(t *testing.T) learning.LessonStore
	Cases    func(t *testing.T) learning.CaseStore
	Switches func(t *testing.T) learning.Switches
	Tickets  func(t *testing.T) learning.TicketSender
}

const (
	tenant    = "acme"
	agent     = "refund"
	runOne    = "run_1"
	lessonOne = "L-1"
	owner     = "owner"
)

func monday(week int) time.Time {
	return time.Date(2026, 11, 2+7*week, 9, 0, 0, 0, time.UTC)
}

func lessonOf(id, fingerprint string, state learning.State, week int) learning.Lesson {
	return learning.Lesson{
		ID: id, Agent: agent, AgentVersion: "1.0.0", Kind: learning.KindKnowledge, Path: learning.PathData,
		Text: "Digital goods are refunded within 14 days.", Target: "policies",
		Evidence: learning.Evidence{
			Reason: "approver-changed", Rationale: "approvers changed the answer", Runs: []string{runOne},
			Roles: []learning.RoleCount{{Role: "approver", People: 2}}, Data: map[string]float64{"runs": 3},
		},
		Expects: learning.MeasureWorks, Confidence: 0.8, Fingerprint: fingerprint, State: state,
		Created: monday(week), Updated: monday(week),
	}
}

// Run runs every check of every store the harness makes.
func Run(t *testing.T, h Harness) {
	t.Helper()
	t.Helper()
	if h.Lessons != nil {
		t.Run("a lesson round-trips and one fingerprint holds one open proposal", func(t *testing.T) { lessons(t, h) })
		t.Run("a state moves only from the state expected", func(t *testing.T) { moves(t, h) })
		t.Run("refusals, weekly rows and cursors are kept by tenant", func(t *testing.T) { kept(t, h) })
	}
	if h.Cases != nil {
		t.Run("a case is kept once per agent, run and sort, newest first", func(t *testing.T) { cases(t, h) })
	}
	if h.Switches != nil {
		t.Run("an agent's switch, else every agent's, else off", func(t *testing.T) { switches(t, h) })
	}
	if h.Tickets != nil {
		t.Run("a lesson has one ticket, found by its lesson", func(t *testing.T) { tickets(t, h) })
	}
}

func lessons(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Lessons(t)
	proposed := lessonOf(lessonOne, "fp", learning.StateProposed, 0)
	must(t, s.Save(ctx, tenant, proposed))
	got, found, err := s.Lesson(ctx, tenant, lessonOne)
	must(t, err)
	want(t, found && got.Text == proposed.Text && got.Evidence.Roles[0].People == 2 && got.Confidence == 0.8,
		"the lesson read back as %+v", got)
	err = s.Save(ctx, tenant, lessonOf("L-2", "fp", learning.StateWaiting, 1))
	want(t, errors.Is(err, learning.ErrOpenProposal), "a second open lesson of one fingerprint gave %v", err)
	must(t, s.Save(ctx, tenant, lessonOf("L-3", "fp", learning.StateRefused, 1)))
	must(t, s.Save(ctx, "other", lessonOf("L-4", "fp", learning.StateProposed, 1)))
	open, err := s.Open(ctx, tenant, agent)
	must(t, err)
	want(t, len(open) == 1 && open[0].ID == lessonOne, "the open lessons are %+v", open)
	_, found, err = s.Lesson(ctx, tenant, "L-4")
	must(t, err)
	want(t, !found, "another tenant's lesson was read")
}

func moves(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Lessons(t)
	must(t, s.Save(ctx, tenant, lessonOf(lessonOne, "fp", learning.StateProposed, 0)))
	moved, err := s.SetState(ctx, tenant, lessonOne, learning.StateWaiting, learning.StateApproved)
	must(t, err)
	want(t, !moved, "a lesson moved from a state it was not in")
	moved, err = s.SetState(ctx, tenant, lessonOne, learning.StateProposed, learning.StateRefused)
	must(t, err)
	want(t, moved, "a lesson did not move from its own state")
	moved, err = s.SetState(ctx, tenant, "missing", learning.StateProposed, learning.StateRefused)
	must(t, err)
	want(t, !moved, "a missing lesson moved")
	must(t, s.Save(ctx, tenant, lessonOf("L-2", "fp", learning.StateProposed, 1)))
	_, err = s.SetState(ctx, tenant, lessonOne, learning.StateRefused, learning.StateProposed)
	want(t, errors.Is(err, learning.ErrOpenProposal), "reopening beside an open twin gave %v", err)
}

func kept(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Lessons(t)
	must(t, s.Refuse(ctx, tenant, learning.Refusal{Lesson: lessonOne, Agent: agent, Fingerprint: "fp", At: monday(0)}))
	refused, err := s.Refused(ctx, tenant, "fp")
	must(t, err)
	other, err := s.Refused(ctx, "other", "fp")
	must(t, err)
	want(t, refused && !other, "the refusal read %v here and %v in another tenant", refused, other)
	for week, cost := range []int64{10, 12, 9, 11, 14, 20} {
		row := learning.Numbers{
			Agent: agent, Week: monday(week).Format("2006-01-02"), Runs: 10, CostMicros: cost,
			Signals: map[learning.SignalKind]int{learning.SignalFailure: week},
		}
		must(t, s.SaveNumbers(ctx, tenant, row))
	}
	rows, err := s.Numbers(ctx, tenant, agent, 4)
	must(t, err)
	want(t, len(rows) == 4 && rows[0].CostMicros == 20 && rows[3].CostMicros == 9 &&
		rows[0].Signals[learning.SignalFailure] == 5, "the last four rows are %+v", rows)
	cursor, since, err := s.Cursor(ctx, tenant, agent)
	must(t, err)
	want(t, cursor == "" && since.IsZero(), "a scan that never ran has cursor %q", cursor)
	must(t, s.SaveCursor(ctx, tenant, agent, "page-3", monday(1)))
	cursor, since, err = s.Cursor(ctx, tenant, agent)
	must(t, err)
	want(t, cursor == "page-3" && since.Equal(monday(1)), "the cursor read back as %q %v", cursor, since)
}

func cases(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Cases(t)
	for _, run := range []string{runOne, "run_2", runOne} {
		kept := learning.Case{
			Agent: agent, Run: run, Sort: learning.SortKept, Input: json.RawMessage(`{"order":1}`),
			Answers: json.RawMessage(`[]`), Output: json.RawMessage(`{"ok":true}`),
		}
		must(t, s.Keep(ctx, tenant, kept))
	}
	must(t, s.Keep(ctx, tenant, learning.Case{
		Agent: agent, Run: "run_3", Sort: learning.SortExposing,
		Input: json.RawMessage(`{}`), Answers: json.RawMessage(`[]`), Output: json.RawMessage(`{}`),
	}))
	all, err := s.Cases(ctx, tenant, agent, learning.SortKept, 10)
	must(t, err)
	want(t, len(all) == 2 && all[0].Run == runOne && string(all[0].Output) == `{"ok":true}`, "kept cases %+v", all)
	one, err := s.Cases(ctx, tenant, agent, learning.SortKept, 1)
	must(t, err)
	want(t, len(one) == 1, "a limit of one gave %d", len(one))
	none, err := s.Cases(ctx, "other", agent, learning.SortKept, 10)
	must(t, err)
	want(t, len(none) == 0, "another tenant read %d cases", len(none))
}

func switches(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Switches(t)
	off, err := s.Get(ctx, tenant, agent)
	must(t, err)
	want(t, !off.On, "an agent with no switch reads on")
	must(t, s.Set(ctx, tenant, learning.Switch{Agent: learning.EveryAgent, On: true, By: owner, At: monday(0)}))
	every, err := s.Get(ctx, tenant, agent)
	must(t, err)
	want(t, every.On, "the switch of every agent did not reach refund")
	must(t, s.Set(ctx, tenant, learning.Switch{Agent: agent, On: false, By: owner, At: monday(1)}))
	own, err := s.Get(ctx, tenant, agent)
	must(t, err)
	want(t, !own.On && own.By == owner, "the agent's own switch did not win: %+v", own)
	elsewhere, err := s.Get(ctx, "other", agent)
	must(t, err)
	want(t, !elsewhere.On, "another tenant read the switch")
}

func tickets(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Tickets(t)
	_, found, err := s.Find(ctx, lessonOne)
	must(t, err)
	want(t, !found, "a lesson with no ticket found one")
	ticket, err := s.Create(ctx, learning.Brief{Lesson: lessonOne, Agent: agent, Title: "Check the order date"})
	must(t, err)
	again, found, err := s.Find(ctx, lessonOne)
	must(t, err)
	want(t, found && again.Key == ticket.Key && ticket.Key != "" && ticket.Lesson == lessonOne,
		"the ticket %+v was not found as %+v", ticket, again)
}
