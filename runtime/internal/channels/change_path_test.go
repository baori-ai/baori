package channels_test

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/teams"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	eventSubject = "subject"
	startName    = "start.dateTime"
	endName      = "end.dateTime"
	proposedFrom = "2026-11-24T10:00:00"
	proposedTo   = "2026-11-24T11:00:00"
	startParent  = "start"
	endSentence  = "The end must be after the start."
	timeSentence = "Give a time, such as 2026-11-24T10:00:00."
)

func eventNote() engine.ChannelNote {
	return engine.ChannelNote{
		Kind: engine.NoteRequested, Agent: "meeting-follow-up", Title: "Book the meeting", Risk: "medium",
		Via: map[string]any{slackChannel: "19:fake@thread.tacv2"},
		Approval: store.Approval{
			ID: firstApproval, RunID: "run_1", Approvers: []string{supportLead}, Count: 1,
			CanChange:   []string{eventSubject, startName, endName},
			ChangeKinds: map[string]string{eventSubject: bind.KindText, startName: bind.KindStart, endName: bind.KindEnd},
			Status:      store.ApprovalPending, Revision: 1, ExpiresAt: time.Unix(1793800800, 0),
			Proposed: map[string]any{
				eventSubject: "Follow-up",
				"start":      map[string]any{"dateTime": proposedFrom, "timeZone": "Europe/Amsterdam"},
				"end":        map[string]any{"dateTime": proposedTo, "timeZone": "Europe/Amsterdam"},
				"attendees":  []any{map[string]any{"emailAddress": map[string]any{"address": "ana@example.com"}}},
			},
		},
	}
}

func submit(change map[string]string) channels.Press {
	given := press(channels.PressSubmit, saraUser)
	given.Change = change
	return given
}

// TestTheTeamsFormShowsTheNestedProposedValues proves AC-4 on the card: the change form fills each dotted canChange
// name with the proposed nested value.
//
// @obligation AC-4
func TestTheTeamsFormShowsTheNestedProposedValues(t *testing.T) {
	card := channels.Compose(eventNote(), "http://127.0.0.1:4317/")
	got := map[string]any{}
	for _, value := range card.Values {
		got[value.Name] = value.Proposed
	}
	if got[startName] != proposedFrom || got[endName] != proposedTo || got[eventSubject] != "Follow-up" {
		t.Errorf("got %v, want the nested start and end and the subject", got)
	}
	d := newInvokeDesk(t, eventNote())
	form := d.answer(press(channels.PressChange, saraUser), ownTenant, teams.FakeService).Body.String()
	if !strings.Contains(form, proposedFrom) || !strings.Contains(form, `"id":"end.dateTime"`) {
		t.Errorf("got %s, want the form to carry the proposed start and the dotted end field", form)
	}
}

// TestATeamsChangeMustLeaveTheEndAfterTheStart proves AC-10 and AC-9 on the Teams fake: an end at or before the start,
// or only the start moved past the proposed end, is answered with the end-after-start sentence and nothing is
// answered, so the card keeps waiting; a time that is no ISO date-time, or that carries an offset (Z or +02:00) the
// proposed local time has none of, is answered with the time sentence; an end one second after the start is passed on.
//
// @obligation AC-10 AC-9
func TestATeamsChangeMustLeaveTheEndAfterTheStart(t *testing.T) {
	cases := []struct {
		name   string
		change map[string]string
		want   string
	}{
		{"equal", map[string]string{endName: proposedFrom}, endSentence},
		{"one second before", map[string]string{endName: "2026-11-24T09:59:59"}, endSentence},
		{"only the start past the end", map[string]string{startName: "2026-11-24T12:00:00"}, endSentence},
		{"not a time", map[string]string{startName: "tomorrow at ten"}, timeSentence},
		{"an end in UTC", map[string]string{endName: "2026-11-24T12:00:00Z"}, timeSentence},
		{"a start with an offset", map[string]string{startName: "2026-11-24T09:00:00+02:00"}, timeSentence},
		{
			"a mixed pair",
			map[string]string{startName: "2026-11-24T12:00:00", endName: "2026-11-24T13:00:00+02:00"},
			timeSentence,
		},
		{"one second after", map[string]string{endName: "2026-11-24T10:00:01"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newInvokeDesk(t, eventNote())
			body := d.answer(submit(tc.change), ownTenant, teams.FakeService).Body.String()
			if tc.want == "" {
				if len(d.engine.answers) != 1 || d.engine.answers[0].Answer.Change[endName] != "2026-11-24T10:00:01" {
					t.Errorf("got %+v and %s, want the change passed on", d.engine.answers, body)
				}
				return
			}
			if !strings.Contains(body, tc.want) || len(d.engine.answers) != 0 {
				t.Errorf("got %s with %d answers, want %q and no answer", body, len(d.engine.answers), tc.want)
			}
		})
	}
}

// TestATeamsChangeOutsideTheDottedNamesIsRefused proves AC-5 on the Teams fake: a change to the time zone, the
// attendees or a whole parent object is refused as not changeable and nothing is answered.
//
// @obligation AC-5
func TestATeamsChangeOutsideTheDottedNamesIsRefused(t *testing.T) {
	for _, name := range []string{"start.timeZone", "attendees", "start", "start.dateTime.x"} {
		t.Run(name, func(t *testing.T) {
			d := newInvokeDesk(t, eventNote())
			body := d.answer(submit(map[string]string{name: "x"}), ownTenant, teams.FakeService).Body.String()
			if !strings.Contains(body, "This field cannot be changed here.") || len(d.engine.answers) != 0 {
				t.Errorf("got %s with %d answers, want the field refused", body, len(d.engine.answers))
			}
		})
	}
}

// TestATeamsTextFieldTakesDigits proves AC-9 on the Teams fake: a text-marked subject takes a changed subject with
// digits as text.
//
// @obligation AC-9
func TestATeamsTextFieldTakesDigits(t *testing.T) {
	d := newInvokeDesk(t, eventNote())
	d.answer(submit(map[string]string{eventSubject: "Q3 follow-up, 2 actions"}), ownTenant, teams.FakeService)
	if len(d.engine.answers) != 1 || d.engine.answers[0].Answer.Change[eventSubject] != "Q3 follow-up, 2 actions" {
		t.Errorf("got %+v, want the subject passed on as text", d.engine.answers)
	}
}

// TestATeamsChangeToAFieldAndAFieldInsideItIsRefused proves a submitted change naming a parent and its child is refused
// on the card as not changeable, with nothing answered, so the guard never has to apply both.
//
// @obligation AC-5
func TestATeamsChangeToAFieldAndAFieldInsideItIsRefused(t *testing.T) {
	note := eventNote()
	note.Approval.CanChange = append(note.Approval.CanChange, startParent)
	d := newInvokeDesk(t, note)
	change := map[string]string{startParent: "x", startName: "2026-11-24T09:00:00"}
	body := d.answer(submit(change), ownTenant, teams.FakeService).Body.String()
	if !strings.Contains(body, "This field cannot be changed here.") || len(d.engine.answers) != 0 {
		t.Errorf("got %s with %d answers, want the inner field refused", body, len(d.engine.answers))
	}
}

// TestATeamsChangeIsCheckedAgainstWhatWasAgreedBefore proves AC-10 and AC-5 on the Teams fake when an earlier approver
// already agreed a change: an end moved before the agreed start is answered with the end-after-start sentence, and a
// change to a parent of a field agreed before is refused as not changeable; nothing is answered in either case.
//
// @obligation AC-10 AC-5
func TestATeamsChangeIsCheckedAgainstWhatWasAgreedBefore(t *testing.T) {
	cases := []struct {
		name   string
		extra  []string
		change map[string]string
		want   string
	}{
		{"an end before the agreed start", nil, map[string]string{endName: "2026-11-24T10:15:00"}, endSentence},
		{
			"a parent of an agreed field",
			[]string{startParent},
			map[string]string{startParent: "x"},
			"This field cannot be changed here.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			note := eventNote()
			note.Approval.CanChange = append(note.Approval.CanChange, tc.extra...)
			note.Approval.Agreed = map[string]any{startName: "2026-11-24T10:30:00"}
			d := newInvokeDesk(t, note)
			body := d.answer(submit(tc.change), ownTenant, teams.FakeService).Body.String()
			if !strings.Contains(body, tc.want) || len(d.engine.answers) != 0 {
				t.Errorf("got %s with %d answers, want %q and no answer", body, len(d.engine.answers), tc.want)
			}
		})
	}
}

// TestATeamsDottedNameTheProposalLacksIsRefused proves AC-4 on the Teams fake: a dotted canChange name with no value in
// the proposal is refused as not changeable, since a change never adds a branch the proposal lacks.
//
// @obligation AC-4
func TestATeamsDottedNameTheProposalLacksIsRefused(t *testing.T) {
	note := eventNote()
	note.Approval.CanChange = append(note.Approval.CanChange, "location.displayName")
	d := newInvokeDesk(t, note)
	change := map[string]string{"location.displayName": "Room 2"}
	body := d.answer(submit(change), ownTenant, teams.FakeService).Body.String()
	if !strings.Contains(body, "This field cannot be changed here.") || len(d.engine.answers) != 0 {
		t.Errorf("got %s with %d answers, want the missing branch refused", body, len(d.engine.answers))
	}
}
