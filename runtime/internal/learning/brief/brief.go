// Package brief makes the one brief record of an agent change lesson and renders it for both readers: the Jira ticket
// and the Claude Code brief a developer downloads or pastes. It also settles the answer to a proposal, serves the
// downloadable brief and the weekly report to the console, and registers the five built-in tools Momo's flow reaches
// them through. It is code only; the prose in a brief is the lesson's own text.
package brief

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Version is the version of the brief record, the const of the brief schema.
const Version = 1

// ErrNotATicketLesson marks a lesson that leaves as data, which makes no brief.
var ErrNotATicketLesson = errors.New("only a lesson that changes the agent itself makes a brief")

const titleWidth = 120

// Build makes the brief of a lesson that leaves as a ticket, with its cases ready as test cases: the case that
// exposed the lesson first, then the good cases kept.
func Build(l learning.Lesson, cases []learning.Case) (learning.Brief, error) {
	if l.Path != learning.PathTicket {
		return learning.Brief{}, fmt.Errorf("%w: lesson %s is %s", ErrNotATicketLesson, l.ID, l.Path)
	}
	ordered := append([]learning.Case{}, cases...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Sort == learning.SortExposing && ordered[j].Sort != learning.SortExposing
	})
	return learning.Brief{
		Lesson: l.ID, Agent: l.Agent, AgentVersion: l.AgentVersion, Title: titleOf(l),
		Change:   fmt.Sprintf("%s\n\nChange the %s of %s: %s.", l.Text, l.Kind, l.Agent, l.Target),
		Why:      strings.TrimSpace(l.Evidence.Reason + ". " + l.Evidence.Rationale),
		Evidence: l.Evidence, Cases: ordered, Acceptance: acceptanceOf(l, ordered),
	}, nil
}

func titleOf(l learning.Lesson) string {
	line, _, _ := strings.Cut(strings.TrimSpace(l.Text), "\n")
	if len(line) > titleWidth {
		line = line[:titleWidth]
	}
	return l.Agent + ": " + line
}

func acceptanceOf(l learning.Lesson, cases []learning.Case) []string {
	lines := []string{fmt.Sprintf("The %s of %s moves the right way: %s.", l.Expects, l.Agent, expectation(l.Expects))}
	for _, c := range cases {
		if c.Sort == learning.SortExposing {
			lines = append(lines, "Run "+c.Run+" replayed with its recorded tool answers no longer gives the output "+
				"that exposed this lesson.")
			continue
		}
		lines = append(lines, "Run "+c.Run+" replayed with its recorded tool answers still gives the output kept "+
			"with it.")
	}
	return append(lines, "The change carries the lesson id "+l.ID+", so production is measured against it once shipped.")
}

func expectation(m learning.Measure) string {
	switch m {
	case learning.MeasureCosts:
		return "it costs less per run"
	case learning.MeasureSafe:
		return "more guard checks pass"
	case learning.MeasureWorks, learning.MeasureSuccess:
		return "more runs end well"
	}
	return "more runs end well"
}

type caseRecord struct {
	Run     string          `json:"run"`
	Input   json.RawMessage `json:"input"`
	Answers json.RawMessage `json:"answers"`
	Output  json.RawMessage `json:"output"`
}

type record struct {
	Lesson       string            `json:"lesson"`
	Agent        string            `json:"agent"`
	AgentVersion string            `json:"agentVersion"`
	Title        string            `json:"title"`
	Change       string            `json:"change"`
	Why          string            `json:"why"`
	Evidence     learning.Evidence `json:"evidence"`
	Cases        []caseRecord      `json:"cases"`
	Acceptance   []string          `json:"acceptance"`
	Version      int               `json:"version"`
}

// Document is the versioned brief record as JSON, the shape of the brief schema, which both renderings read.
func Document(b learning.Brief) ([]byte, error) {
	cases := make([]caseRecord, 0, len(b.Cases))
	for _, c := range b.Cases {
		cases = append(cases, caseRecord{
			Run: c.Run, Input: orNull(c.Input), Answers: orNull(c.Answers), Output: orNull(c.Output),
		})
	}
	body, err := json.Marshal(record{
		Lesson: b.Lesson, Agent: b.Agent, AgentVersion: b.AgentVersion, Title: b.Title, Change: b.Change, Why: b.Why,
		Evidence: b.Evidence, Cases: cases, Acceptance: b.Acceptance, Version: Version,
	})
	if err != nil {
		return nil, fmt.Errorf("writing the brief of lesson %s: %w", b.Lesson, err)
	}
	return body, nil
}

func orNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}
