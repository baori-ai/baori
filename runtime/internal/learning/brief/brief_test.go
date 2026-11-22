package brief_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
)

const (
	lessonID     = "L-01J8ZQ4V7W3N5X9R2T6Y8B0C1D"
	refundsAgent = "refunds"
	exposingRun  = "run_exposing"
	lessonField  = "lesson"
)

func ticketLesson() learning.Lesson {
	return learning.Lesson{
		ID: lessonID, Agent: refundsAgent, AgentVersion: "2.3.0", Kind: learning.KindPrompt, Path: learning.PathTicket,
		Text: "Ask for the order number before quoting a refund.\nThe order number settles the policy.", Target: "quote",
		Evidence: learning.Evidence{
			Reason: "approver-changed", Rationale: "approvers changed the quote in 4 of 9 runs",
			Runs:  []string{"run_1", "run_2"},
			Roles: []learning.RoleCount{{Role: "approver", People: 3}}, Data: map[string]float64{"runs": 9, "changed": 4},
		},
		Expects: learning.MeasureSuccess, Confidence: 0.8, Fingerprint: "f-1", State: learning.StateApproved,
	}
}

func casesOf() []learning.Case {
	return []learning.Case{
		{
			Agent: refundsAgent, Run: "run_kept", Sort: learning.SortKept, Input: json.RawMessage(`{"order":"1042"}`),
			Answers: json.RawMessage(`{"lookup":{"total":12}}`), Output: json.RawMessage(`{"quote":12}`),
		},
		{Agent: refundsAgent, Run: exposingRun, Sort: learning.SortExposing, Input: json.RawMessage(`{"order":""}`)},
	}
}

// @obligation AC-76
// TestOneBriefRendersBothReaders makes one brief of an approved agent change lesson and renders the ticket and the
// Claude Code brief from it, finding the same lesson id, agent, version, evidence, acceptance lines and cases in both.
func TestOneBriefRendersBothReaders(t *testing.T) {
	b, err := brief.Build(ticketLesson(), casesOf())
	if err != nil {
		t.Fatal(err)
	}
	if b.Cases[0].Run != exposingRun || !strings.HasPrefix(b.Title, "refunds: Ask for the order number") {
		t.Errorf("the brief is %+v", b)
	}
	ticket := brief.Jira(b)
	if !strings.Contains(ticket.Summary, lessonID) || !strings.HasPrefix(ticket.Description, "Lesson: "+lessonID) {
		t.Errorf("the ticket does not carry the lesson id: %q", ticket.Summary)
	}
	claude := brief.ClaudeCode(b)
	checkReading(t, "ticket", ticket.Description, b)
	checkReading(t, "claude", claude, b)
	if !strings.Contains(claude, "Baori agent refunds") {
		t.Error("the Claude Code brief has no instruction")
	}
	checkAcceptance(t, b)
}

// checkReading finds the lesson facts, the evidence and the cases in one reading of the brief.
func checkReading(t *testing.T, name, reading string, b learning.Brief) {
	t.Helper()
	wants := []string{
		lessonID, "refunds 2.3.0", "approver-changed", "approvers changed the quote", "run_1, run_2",
		"Role approver: 3 different people", "changed: 4", exposingRun, "run_kept", `"order": "1042"`, `"total": 12`,
	}
	wants = append(wants, b.Acceptance...)
	for _, want := range wants {
		if !strings.Contains(reading, want) {
			t.Errorf("the %s reading lacks %q", name, want)
		}
	}
}

// checkAcceptance holds the four acceptance lines of an agent change: the measure, what stops and what still works.
func checkAcceptance(t *testing.T, b learning.Brief) {
	t.Helper()
	if len(b.Acceptance) != 4 || !strings.Contains(b.Acceptance[1], "no longer gives") ||
		!strings.Contains(b.Acceptance[2], "still gives") {
		t.Errorf("the acceptance lines are %q", b.Acceptance)
	}
}

// @obligation AC-76
// TestTheBriefRecordIsVersionedAndNamesNoPerson writes the record and reads its keys back.
func TestTheBriefRecordIsVersionedAndNamesNoPerson(t *testing.T) {
	b, err := brief.Build(ticketLesson(), casesOf())
	if err != nil {
		t.Fatal(err)
	}
	document, err := brief.Document(b)
	if err != nil {
		t.Fatal(err)
	}
	var read map[string]any
	if err := json.Unmarshal(document, &read); err != nil {
		t.Fatal(err)
	}
	checkRecordKeys(t, read)
	if read["version"] != float64(brief.Version) || read[lessonField] != lessonID {
		t.Errorf("the record is %v", read)
	}
	cases := read["cases"].([]any)
	if first := cases[0].(map[string]any); first["answers"] != nil || first["output"] != nil || len(first) != 4 {
		t.Errorf("a case with no answers is %v, want null answers and output and no sort", first)
	}
}

// checkRecordKeys finds every key the brief record must carry.
func checkRecordKeys(t *testing.T, read map[string]any) {
	t.Helper()
	keys := []string{
		lessonField, "agent", "agentVersion", "title", "change", "why", "evidence", "cases", "acceptance", "version",
	}
	for _, key := range keys {
		if _, found := read[key]; !found {
			t.Errorf("the record lacks %s", key)
		}
	}
}

// @obligation AC-76
// TestADataLessonMakesNoBrief refuses a lesson that leaves as data.
func TestADataLessonMakesNoBrief(t *testing.T) {
	l := ticketLesson()
	l.Path = learning.PathData
	_, err := brief.Build(l, nil)
	if err == nil || !strings.Contains(err.Error(), "only a lesson that changes the agent") {
		t.Errorf("a data lesson gave %v", err)
	}
}

// @obligation AC-76
// TestALongLessonTitleIsCut keeps a ticket title to a line.
func TestALongLessonTitleIsCut(t *testing.T) {
	l := ticketLesson()
	l.Text = strings.Repeat("x", 300)
	l.Expects = learning.MeasureCosts
	b, err := brief.Build(l, nil)
	if err != nil || len(b.Title) > 130 || !strings.Contains(b.Acceptance[0], "costs less") {
		t.Errorf("the title is %d long, %v, %q", len(b.Title), err, b.Acceptance)
	}
	l.Expects = learning.MeasureSafe
	if safe, _ := brief.Build(l, nil); !strings.Contains(safe.Acceptance[0], "guard checks") {
		t.Errorf("the safe measure reads %q", safe.Acceptance[0])
	}
}
