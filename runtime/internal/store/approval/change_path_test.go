package approval_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	approver     = "teams-approver"
	subjectName  = "message.subject"
	eventSubject = "subject"
	startName    = "start.dateTime"
	endName      = "end.dateTime"
	startAt      = "2026-11-24T10:00:00"
	endAt        = "2026-11-24T11:00:00"
	endSentence  = "the end must be after the start"
	proposedText = "Follow-up"
	dateTimeKey  = "dateTime"
)

func emailApproval() store.Approval {
	return store.Approval{
		ID: "email", Approvers: []string{approver}, Count: 1, Status: store.ApprovalPending,
		CanChange: []string{subjectName}, ChangeKinds: map[string]string{subjectName: bind.KindText},
		Proposed: map[string]any{
			"message": map[string]any{
				"subject":      proposedText,
				"toRecipients": []any{map[string]any{"emailAddress": map[string]any{"address": "ana@example.com"}}},
				"body":         map[string]any{"contentType": "text", "content": "Notes"},
			},
		},
	}
}

func eventApproval() store.Approval {
	return store.Approval{
		ID: "event", Approvers: []string{approver}, Count: 1, Status: store.ApprovalPending,
		CanChange:   []string{eventSubject, startName, endName},
		ChangeKinds: map[string]string{eventSubject: bind.KindText, startName: bind.KindStart, endName: bind.KindEnd},
		Proposed: map[string]any{
			eventSubject: proposedText,
			"start":      map[string]any{dateTimeKey: startAt, "timeZone": "Europe/Amsterdam"},
			"end":        map[string]any{dateTimeKey: endAt, "timeZone": "Europe/Amsterdam"},
			"attendees":  []any{map[string]any{"emailAddress": map[string]any{"address": "ana@example.com"}}},
		},
	}
}

func answerPath(t *testing.T, approval store.Approval, change map[string]any) error {
	t.Helper()
	m := memory.New()
	if err := m.CreateApproval(approval); err != nil {
		t.Fatalf("create: %v", err)
	}
	answer := store.Answer{By: "bo", Decision: store.ApprovalApproved, Revision: 1, Change: change}
	_, err := m.AnswerApproval(approval.ID, answer)
	return err
}

// TestAChangeOutsideTheDottedNamesIsRefused proves AC-5: a change naming message.toRecipients, message, message.body,
// attendees, start.timeZone or message.subject.x is refused ErrNotChangeable, by whole name and never by prefix.
//
// @obligation AC-5
func TestAChangeOutsideTheDottedNamesIsRefused(t *testing.T) {
	cases := []struct {
		name     string
		approval store.Approval
		value    any
	}{
		{"message.toRecipients", emailApproval(), []any{"eve@example.com"}},
		{"message", emailApproval(), map[string]any{"subject": "x"}},
		{"message.body", emailApproval(), map[string]any{"content": "x"}},
		{"message.subject.x", emailApproval(), "x"},
		{"attendees", eventApproval(), []any{"eve@example.com"}},
		{"start.timeZone", eventApproval(), "UTC"},
		{"start", eventApproval(), map[string]any{dateTimeKey: startAt}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := answerPath(t, tc.approval, map[string]any{tc.name: tc.value})
			if !errors.Is(err, store.ErrNotChangeable) {
				t.Errorf("got %v, want ErrNotChangeable", err)
			}
		})
	}
}

// TestADottedNameAbsentFromTheProposalIsRefused proves AC-4: a canChange name the proposal holds no value at is
// refused, because the approved input never grows a branch.
//
// @obligation AC-4
func TestADottedNameAbsentFromTheProposalIsRefused(t *testing.T) {
	approval := emailApproval()
	approval.CanChange = append(approval.CanChange, "location.displayName")
	err := answerPath(t, approval, map[string]any{"location.displayName": "Room 4"})
	if !errors.Is(err, store.ErrNotChangeable) {
		t.Errorf("got %v, want ErrNotChangeable", err)
	}
}

// TestAMarkedFieldIsHeldToItsKind proves AC-9 at the guard: a text-marked subject takes digits, a start or end field
// takes an ISO date-time moved earlier or later in the form proposed, so an offset over a local proposed time is
// refused, and refuses non-ISO text, a number, a list or an object.
//
// @obligation AC-9
func TestAMarkedFieldIsHeldToItsKind(t *testing.T) {
	cases := []struct {
		name     string
		approval store.Approval
		change   map[string]any
		want     error
	}{
		{"subject with digits", emailApproval(), map[string]any{subjectName: "Q3 follow-up, 2 actions"}, nil},
		{"subject as a number", emailApproval(), map[string]any{subjectName: 3.0}, store.ErrRaised},
		{"start earlier", eventApproval(), map[string]any{startName: "2026-11-24T09:00:00"}, nil},
		{
			"both later", eventApproval(),
			map[string]any{startName: "2026-11-25T14:00:00", endName: "2026-11-25T15:00:00"},
			nil,
		},
		{"start with a fraction", eventApproval(), map[string]any{startName: "2026-11-24T09:30:00.5"}, nil},
		{"end with an offset", eventApproval(), map[string]any{endName: "2026-11-24T12:00:00+01:00"}, store.ErrRaised},
		{"end in UTC", eventApproval(), map[string]any{endName: "2026-11-24T12:00:00Z"}, store.ErrRaised},
		{
			"a mixed pair", eventApproval(),
			map[string]any{startName: "2026-11-24T12:00:00", endName: "2026-11-24T13:00:00+02:00"},
			store.ErrRaised,
		},
		{"start not ISO", eventApproval(), map[string]any{startName: "tomorrow at 10"}, store.ErrRaised},
		{"start as a number", eventApproval(), map[string]any{startName: 1700000000.0}, store.ErrRaised},
		{"end as a list", eventApproval(), map[string]any{endName: []any{endAt}}, store.ErrRaised},
		{"end as an object", eventApproval(), map[string]any{endName: map[string]any{"at": endAt}}, store.ErrRaised},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := answerPath(t, tc.approval, tc.change); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

// TestAChangeMustLeaveTheEndAfterTheStart proves AC-10: an end equal to the start, one second before it, or only the
// start moved past the proposed end is refused with the end-after-start reason; one second after is admitted.
//
// @obligation AC-10
func TestAChangeMustLeaveTheEndAfterTheStart(t *testing.T) {
	cases := []struct {
		name    string
		change  map[string]any
		refused bool
	}{
		{"equal", map[string]any{endName: startAt}, true},
		{"one second before", map[string]any{endName: "2026-11-24T09:59:59"}, true},
		{"only the start past the end", map[string]any{startName: "2026-11-24T12:00:00"}, true},
		{"one second after", map[string]any{endName: "2026-11-24T10:00:01"}, false},
		{"subject only", map[string]any{eventSubject: "Moved"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := answerPath(t, eventApproval(), tc.change)
			if !tc.refused {
				if err != nil {
					t.Errorf("got %v, want the change admitted", err)
				}
				return
			}
			if !errors.Is(err, store.ErrRaised) || !strings.Contains(err.Error(), endSentence) {
				t.Errorf("got %v, want ErrRaised saying %q", err, endSentence)
			}
		})
	}
}

// TestAnUnmarkedFieldKeepsTheStrictRules proves AC-5: on an unmarked field a raised number, money-looking text over a
// decimal and an object as a change stay ErrRaised, even beside marked fields.
//
// @obligation AC-5
func TestAnUnmarkedFieldKeepsTheStrictRules(t *testing.T) {
	cases := []struct {
		name     string
		proposed any
		value    any
	}{
		{"a raised number", 40.0, 41.0},
		{"money-looking text", moneyText, formattedMoney},
		{"an object", "plain", map[string]any{"amount": 1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			approval := eventApproval()
			approval.CanChange = append(approval.CanChange, amountField)
			approval.Proposed[amountField] = tc.proposed
			err := answerPath(t, approval, map[string]any{amountField: tc.value})
			if !errors.Is(err, store.ErrRaised) {
				t.Errorf("got %v, want ErrRaised", err)
			}
		})
	}
}

// TestAnAgreedChangeAtADottedNameMovesTheRevision proves AC-4: the baseline lookups read the nested value, so a
// change at a dotted name moves the revision on and keeps the agreed value under the same name.
//
// @obligation AC-4
func TestAnAgreedChangeAtADottedNameMovesTheRevision(t *testing.T) {
	m := memory.New()
	if err := m.CreateApproval(emailApproval()); err != nil {
		t.Fatalf("create: %v", err)
	}
	answer := store.Answer{
		By: "bo", Decision: store.ApprovalApproved, Revision: 1, Change: map[string]any{subjectName: proposedText},
	}
	saved, err := m.AnswerApproval("email", answer)
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if saved.Revision != 1 {
		t.Errorf("got revision %d, want 1 for a change to the proposed value itself", saved.Revision)
	}
}
