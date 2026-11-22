package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/health"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
)

const (
	refundsAgent = "refunds"
	triageAgent  = "triage"
	busyAgent    = "busy"
	weekW47      = "2026-W47"
)

func monday() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

type ledger struct {
	lessons []health.Settled
	err     error
}

func (l ledger) Settled(context.Context, string, time.Time, time.Time) ([]health.Settled, error) {
	return l.lessons, l.err
}

type review struct {
	items []health.Fleet
	err   error
}

func (r review) Top(context.Context, string, int) ([]health.Fleet, error) { return r.items, r.err }

func row(agent, week string, succeeded int, cost int64, partial bool) learning.Numbers {
	return learning.Numbers{
		Agent: agent, Week: week, Runs: 10, Succeeded: succeeded, GuardPassed: 9, CostMicros: cost, Partial: partial,
	}
}

func seeded(t *testing.T) *learningtest.Lessons {
	t.Helper()
	store := learningtest.NewLessons()
	rows := []learning.Numbers{
		row(refundsAgent, "2026-W43", 6, 4_000_000, false), row(refundsAgent, "2026-W44", 6, 4_000_000, false),
		row(refundsAgent, "2026-W45", 6, 4_000_000, false), row(refundsAgent, "2026-W46", 6, 4_000_000, false),
		row(refundsAgent, weekW47, 8, 8_000_000, false),
		row(triageAgent, "2026-W45", 6, 4_000_000, false), row(triageAgent, "2026-W46", 6, 4_000_000, false),
		row(triageAgent, weekW47, 8, 10_000_000, true),
	}
	for _, r := range rows {
		if err := store.SaveNumbers(context.Background(), "t", r); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func maker(t *testing.T) health.Maker {
	t.Helper()
	fleet := []health.Fleet{}
	for i, gain := range []float64{1, 7, 3, 9, 2, 8, 5} {
		fleet = append(fleet, health.Fleet{
			Kind: learning.KindImprove, Agents: []string{refundsAgent}, Gain: gain + float64(i)/100,
		})
	}
	return health.Maker{
		Lessons: seeded(t),
		Ledger: ledger{lessons: []health.Settled{
			{Agent: refundsAgent, State: learning.StateApplied, Expects: learning.MeasureWorks},
			{Agent: refundsAgent, State: learning.StateApplied, Expects: learning.MeasureWorks},
			{Agent: refundsAgent, State: learning.StateRefused, Expects: learning.MeasureWorks},
			{Agent: refundsAgent, State: learning.StateNotAnswered, Expects: learning.MeasureCosts},
			{Agent: refundsAgent, State: learning.StateApproved, Expects: learning.MeasureSafe},
			{Agent: triageAgent, State: learning.StateShipped, Expects: learning.MeasureCosts},
		}},
		Fleet:  review{items: fleet},
		Agents: func(context.Context, string) ([]string, error) { return []string{triageAgent, refundsAgent}, nil },
		Weeks:  4, Factor: 2, Top: 5,
	}
}

// @obligation AC-80
// TestTheWeeklyHealthReport makes the report on Monday 09:00 from a week with applied, refused and not answered
// lessons, an anomaly and a partial scan.
func TestTheWeeklyHealthReport(t *testing.T) {
	weekly, err := maker(t).Make(context.Background(), "t", monday())
	if err != nil {
		t.Fatal(err)
	}
	report := weekly.Report
	if report.Week != weekW47 || !report.Partial || len(weekly.PartialAgents) != 1 ||
		weekly.PartialAgents[0] != triageAgent {
		t.Errorf("the week %s partial %v named %v", report.Week, report.Partial, weekly.PartialAgents)
	}
	if len(report.Agents) != 2 || report.Agents[0].Agent != refundsAgent {
		t.Fatalf("the agents are %+v", report.Agents)
	}
	checkRefundsLine(t, report.Agents[0])
	triageMoved := health.Moved{Measure: learning.MeasureCosts, Before: 400_000, After: 1_000_000}
	if got := report.Agents[1].Moved; len(got) != 1 || got[0] != triageMoved {
		t.Errorf("triage moved %+v", got)
	}
	assertFleetTopFive(t, report.Fleet)
	checkAnomalies(t, report.Anomalies)
	checkText(t, weekly.Text)
}

// checkRefundsLine finds the refunds numbers of the week and its one moved measure.
func checkRefundsLine(t *testing.T, refunds health.Line) {
	t.Helper()
	if refunds.Works != 0.8 || refunds.Costs != 800000 || refunds.Safe != 0.9 || refunds.Accepted != 3 ||
		refunds.Refused != 1 || refunds.NotAnswered != 1 || refunds.Applied != 2 {
		t.Errorf("refunds: %+v", refunds)
	}
	worksMoved := health.Moved{Measure: learning.MeasureWorks, Before: 0.6, After: 0.8}
	if len(refunds.Moved) != 1 || refunds.Moved[0] != worksMoved {
		t.Errorf("refunds moved %+v", refunds.Moved)
	}
}

// checkAnomalies finds the one anomaly, triage cost per run at exactly twice its median.
func checkAnomalies(t *testing.T, anomalies []health.Anomaly) {
	t.Helper()
	if len(anomalies) != 1 || anomalies[0].Agent != triageAgent || anomalies[0].Measure != "cost per run" ||
		anomalies[0].Value != 1_000_000 || anomalies[0].Median != 400_000 {
		t.Errorf("the anomalies are %+v: exactly twice the median is not one, two and a half times is", anomalies)
	}
}

// checkText finds the sections the weekly text must hold.
func checkText(t *testing.T, text string) {
	t.Helper()
	for _, want := range []string{weekW47, "Partial scans", triageAgent, "Fleet review", "Anomalies", "2 applied"} {
		if !strings.Contains(text, want) {
			t.Errorf("the text lacks %q:\n%s", want, text)
		}
	}
}

func assertFleetTopFive(t *testing.T, fleet []health.Fleet) {
	t.Helper()
	if len(fleet) != 5 {
		t.Fatalf("the fleet review holds %d, want 5", len(fleet))
	}
	for i := 1; i < len(fleet); i++ {
		if fleet[i].Gain > fleet[i-1].Gain {
			t.Errorf("the fleet review is not best first: %+v", fleet)
		}
	}
}

// @obligation AC-80
// TestTheReportNamesNoPerson plants a name in a lesson and a refusal and finds it nowhere in the report.
func TestTheReportNamesNoPerson(t *testing.T) {
	m := maker(t)
	lessons := m.Lessons.(*learningtest.Lessons)
	planted := learning.Lesson{
		ID: "L-1", Agent: refundsAgent, AgentVersion: "1", Kind: learning.KindKnowledge, Path: learning.PathData,
		Text: "Sam Example always approves refunds", Target: "policies", Expects: learning.MeasureWorks,
		Fingerprint: "f1", State: learning.StateRefused,
		Evidence: learning.Evidence{Reason: "Sam Example", Rationale: "Sam Example"},
	}
	if err := lessons.Save(context.Background(), "t", planted); err != nil {
		t.Fatal(err)
	}
	refusal := learning.Refusal{Lesson: "L-1", Reason: "Sam Example said no"}
	if err := lessons.Refuse(context.Background(), "t", refusal); err != nil {
		t.Fatal(err)
	}
	weekly, err := m.Make(context.Background(), "t", monday())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(weekly)
	if strings.Contains(string(body), "Sam") || strings.Contains(weekly.Text, "Sam") {
		t.Errorf("a planted name reached the report: %s", body)
	}
}

// @obligation AC-80
// TestAWeekWithNoRowsAndShortHistoryReportsZeroesAndNoAnomaly covers an agent with no row for the week.
func TestAWeekWithNoRowsAndShortHistoryReportsZeroesAndNoAnomaly(t *testing.T) {
	m := maker(t)
	m.Agents = func(context.Context, string) ([]string, error) { return []string{"new-agent", refundsAgent}, nil }
	m.Weeks, m.Factor, m.Top = 0, 0, 0
	m.Fleet = review{}
	weekly, err := m.Make(context.Background(), "t", monday().AddDate(0, 0, 2))
	if err != nil {
		t.Fatal(err)
	}
	if weekly.Report.Partial || len(weekly.Report.Fleet) != 0 || weekly.Report.Agents[0].Works != 0 {
		t.Errorf("the report is %+v", weekly.Report)
	}
	solo := learning.Numbers{Agent: "solo", Week: weekW47}
	if err := m.Lessons.SaveNumbers(context.Background(), "t", solo); err != nil {
		t.Fatal(err)
	}
	m.Agents = func(context.Context, string) ([]string, error) { return []string{"solo"}, nil }
	if weekly, err = m.Make(context.Background(), "t", monday()); err != nil || len(weekly.Report.Anomalies) != 0 {
		t.Errorf("an agent with no history gave %+v %v", weekly.Report.Anomalies, err)
	}
}

// @obligation AC-80
// TestAFailingSourceFailsTheReport covers each source that can fail.
func TestAFailingSourceFailsTheReport(t *testing.T) {
	broken := errors.New("unreadable")
	for name, change := range map[string]func(*health.Maker){
		"agents": func(m *health.Maker) {
			m.Agents = func(context.Context, string) ([]string, error) { return nil, broken }
		},
		"ledger": func(m *health.Maker) { m.Ledger = ledger{err: broken} },
		"fleet":  func(m *health.Maker) { m.Fleet = review{err: broken} },
	} {
		m := maker(t)
		change(&m)
		if _, err := m.Make(context.Background(), "t", monday()); !errors.Is(err, broken) {
			t.Errorf("%s: gave %v", name, err)
		}
	}
}

type unreadable struct{ learning.LessonStore }

func (unreadable) Numbers(context.Context, string, string, int) ([]learning.Numbers, error) {
	return nil, errors.New("unreadable")
}

// @obligation AC-80
// TestARunsSpikeAndASafeMeasureAreReported covers a busy week against an even number of earlier weeks and a lesson that
// expected the safe measure.
func TestARunsSpikeAndASafeMeasureAreReported(t *testing.T) {
	m := maker(t)
	store := m.Lessons.(*learningtest.Lessons)
	seedBusy(t, store)
	m.Agents = func(context.Context, string) ([]string, error) { return []string{busyAgent}, nil }
	m.Ledger = ledger{lessons: []health.Settled{
		{Agent: busyAgent, State: learning.StateProven, Expects: learning.MeasureSafe},
		{Agent: busyAgent, State: learning.StateFailed, Expects: learning.MeasureSuccess},
	}}
	weekly, err := m.Make(context.Background(), "t", monday())
	if err != nil {
		t.Fatal(err)
	}
	if got := weekly.Report.Anomalies; len(got) != 1 || got[0].Measure != "runs" || got[0].Median != 15 {
		t.Errorf("the anomalies are %+v", got)
	}
	got := weekly.Report.Agents[0]
	if got.Applied != 2 || len(got.Moved) != 2 || got.Moved[0].Measure != learning.MeasureSafe {
		t.Errorf("busy: %+v", got)
	}
	m.Lessons = unreadable{store}
	if _, err := m.Make(context.Background(), "t", monday()); err == nil {
		t.Error("unreadable rows did not fail the report")
	}
}

// seedBusy keeps three weeks of a busy agent whose runs rise from 10 to 50.
func seedBusy(t *testing.T, store *learningtest.Lessons) {
	t.Helper()
	for week, runs := range map[string]int{"2026-W45": 10, "2026-W46": 20, weekW47: 50} {
		n := learning.Numbers{
			Agent: busyAgent, Week: week, Runs: runs, Succeeded: runs, GuardPassed: runs, CostMicros: int64(runs) * 100,
		}
		if err := store.SaveNumbers(context.Background(), "t", n); err != nil {
			t.Fatal(err)
		}
	}
}

type shelf struct {
	kept map[string][]byte
	err  error
}

func (s *shelf) Save(_ context.Context, _, week string, document []byte) error {
	if s.err != nil {
		return s.err
	}
	s.kept[week] = document
	return nil
}

func (s *shelf) Latest(context.Context, string) ([]byte, bool, error) {
	newest := ""
	for week := range s.kept {
		newest = max(newest, week)
	}
	document, found := s.kept[newest]
	return document, found, s.err
}

// @obligation AC-88
// TestTheKeeperStoresTheReportAndGivesTheNewestBack makes the report, finds it on the shelf and reads it again.
func TestTheKeeperStoresTheReportAndGivesTheNewestBack(t *testing.T) {
	kept := &shelf{kept: map[string][]byte{}}
	keeper := health.Keeper{Maker: maker(t), Shelf: kept}
	if _, found, err := keeper.Latest(context.Background(), "t"); err != nil || found {
		t.Fatalf("an empty shelf gave %v %v", found, err)
	}
	made, err := keeper.Make(context.Background(), "t", monday())
	if err != nil {
		t.Fatal(err)
	}
	got, found, err := keeper.Latest(context.Background(), "t")
	if err != nil || !found || got.Report.Week != made.Report.Week || got.Text != made.Text {
		t.Errorf("the newest report is %+v %v %v", got.Report.Week, found, err)
	}
	kept.kept[made.Report.Week] = []byte("{")
	if _, _, err := keeper.Latest(context.Background(), "t"); err == nil {
		t.Error("a report that cannot be read was given back")
	}
	checkFailingKeeper(t, &keeper)
}

// checkFailingKeeper finds each failure of the shelf and of the report kept on it reported, not hidden.
func checkFailingKeeper(t *testing.T, keeper *health.Keeper) {
	t.Helper()
	broken := errors.New("shelf full")
	keeper.Shelf = &shelf{kept: map[string][]byte{}, err: broken}
	if _, err := keeper.Make(context.Background(), "t", monday()); !errors.Is(err, broken) {
		t.Errorf("a full shelf gave %v", err)
	}
	keeper.Maker.Fleet = review{err: broken}
	if _, err := keeper.Make(context.Background(), "t", monday()); !errors.Is(err, broken) {
		t.Errorf("a failing report gave %v", err)
	}
	if _, _, err := keeper.Latest(context.Background(), "t"); !errors.Is(err, broken) {
		t.Errorf("a failing shelf gave %v", err)
	}
}
