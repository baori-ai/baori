package approval_test

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	amountField    = "amount"
	noteField      = "note"
	currencyField  = "currency"
	recipientField = "recipient"
	expressField   = "express"
	unseenField    = "unseen"
	shownField     = "shownOnly"
	noteText       = "text"
	lead           = "support-lead"
	finance        = "finance"
	saraName       = "sara"
	moneyText      = "140.00"
	formattedMoney = "1,200.00"
)

func pendingApproval(t *testing.T, count int) *memory.Store {
	t.Helper()
	m := memory.New()
	err := m.CreateApproval(store.Approval{
		ID: "ap", Approvers: []string{lead, finance}, Count: count,
		CanChange: []string{amountField}, Status: store.ApprovalPending,
		Proposed: map[string]any{amountField: 140.0}, Shows: map[string]any{noteField: noteText, shownField: 50.0},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return m
}

func approve(by, slot string) store.Answer {
	return store.Answer{By: by, Slot: slot, Decision: store.ApprovalApproved, Revision: 1}
}

func TestASecondAnswerForTheSameSlotIsRefused(t *testing.T) {
	cases := []struct {
		name   string
		count  int
		second store.Answer
		want   error
	}{
		{"named slot taken", 2, approve("bo", lead), store.ErrAlreadyAnswered},
		{"same person other slot", 2, approve("sara", finance), store.ErrAlreadyAnswered},
		{"complete approval", 1, approve("bo", finance), store.ErrAlreadyAnswered},
		{"slot that does not exist", 2, approve("bo", "nobody"), store.ErrNoSuchSlot},
		{
			"field that may not change", 2,
			store.Answer{By: "bo", Decision: store.ApprovalApproved, Change: map[string]any{"orderId": "x"}, Revision: 1},
			store.ErrNotChangeable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := pendingApproval(t, tc.count)
			if _, err := m.AnswerApproval("ap", approve("sara", lead)); err != nil {
				t.Fatalf("first answer: %v", err)
			}
			if _, err := m.AnswerApproval("ap", tc.second); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestWhenEverySlotIsFullAnAnswerWithoutASlotIsRefused(t *testing.T) {
	m := memory.New()
	err := m.CreateApproval(store.Approval{ID: "ap", Approvers: []string{lead}, Count: 2, Status: store.ApprovalPending})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := m.AnswerApproval("ap", approve("sara", "")); err != nil {
		t.Fatalf("first answer: %v", err)
	}
	if _, err := m.AnswerApproval("ap", approve("bo", "")); !errors.Is(err, store.ErrAlreadyAnswered) {
		t.Errorf("got %v, want ErrAlreadyAnswered", err)
	}
}

func TestTheAnswerThatReachesTheCountCompletesTheApproval(t *testing.T) {
	m := pendingApproval(t, 2)
	first, err := m.AnswerApproval("ap", approve("sara", ""))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if first.Status != store.ApprovalPending || first.Answers[0].Slot != lead {
		t.Errorf("first answer: got %+v, want pending with the first open slot", first)
	}
	expectPending(t, m, 1)
	second, err := m.AnswerApproval("ap", approve("bo", ""))
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if second.Status != store.ApprovalApproved || second.Answers[1].Slot != finance {
		t.Errorf("second answer: got %+v, want approved", second)
	}
	expectPending(t, m, 0)
}

func expectPending(t *testing.T, m *memory.Store, want int) {
	t.Helper()
	pending, err := m.PendingApprovals()
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(pending) != want {
		t.Errorf("pending: got %d, want %d", len(pending), want)
	}
}

func TestADeclineCompletesTheApprovalAtOnce(t *testing.T) {
	m := pendingApproval(t, 2)
	got, err := m.AnswerApproval("ap", store.Answer{By: saraName, Decision: store.ApprovalDeclined, Revision: 1})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if got.Status != store.ApprovalDeclined {
		t.Errorf("got %s, want declined", got.Status)
	}
}

func TestApprovalErrorsAreSentinels(t *testing.T) {
	m := pendingApproval(t, 1)
	if _, err := m.AnswerApproval("nope", approve("sara", "")); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown approval: got %v, want ErrNotFound", err)
	}
	if err := m.CreateApproval(store.Approval{ID: "ap"}); !errors.Is(err, store.ErrExists) {
		t.Errorf("repeat create: got %v, want ErrExists", err)
	}
}

func TestAnswersCrossTheApiAsCopies(t *testing.T) {
	m := pendingApproval(t, 2)
	change := map[string]any{amountField: 120.0}
	got, err := m.AnswerApproval("ap", answerWith(saraName, change))
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	got.Answers[0].Change[amountField] = 1.0
	pending, err := m.PendingApprovals()
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if amount := pending[0].Answers[0].Change[amountField]; amount != 120.0 {
		t.Errorf("got %v, want 120", amount)
	}
}

func changeableApproval(t *testing.T) *memory.Store {
	t.Helper()
	m := memory.New()
	err := m.CreateApproval(store.Approval{
		ID: "ap", Approvers: []string{lead}, Count: 1, Status: store.ApprovalPending,
		CanChange: []string{amountField, noteField, shownField, unseenField},
		Proposed:  map[string]any{amountField: 140.0},
		Shows:     map[string]any{amountField: 140.0, noteField: noteText, shownField: 50.0},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return m
}

func TestAChangeMayLowerANumberButNotRaiseIt(t *testing.T) {
	cases := []struct {
		name  string
		field string
		value any
		want  error
	}{
		{"lower", amountField, 120.0, nil},
		{"the same", amountField, 140.0, nil},
		{"lower, as a whole number", amountField, 120, nil},
		{"raised", amountField, 1200.0, store.ErrRaised},
		{"raised, as a whole number", amountField, 1200, store.ErrRaised},
		{"raised through the shown value when nothing is proposed", shownField, 60.0, store.ErrRaised},
		{"lowered through the shown value", shownField, 40.0, nil},
		{"text in place of a number", amountField, "1200", store.ErrRaised},
		{"a list in place of a number", amountField, []any{1200.0}, store.ErrRaised},
		{"text over text", noteField, "other text", nil},
		{"true over text", noteField, true, nil},
		{"null over text", noteField, nil, nil},
		{"a number over text", noteField, 5.0, store.ErrRaised},
		{"an object over text", noteField, map[string]any{amountField: 1200.0}, store.ErrRaised},
		{"a number with nothing to compare", unseenField, 5.0, store.ErrRaised},
		{"text with nothing to compare", unseenField, noteText, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			answer := approve("sara", lead)
			answer.Change = map[string]any{tc.field: tc.value}
			if _, err := changeableApproval(t).AnswerApproval("ap", answer); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

// @obligation AC-25
func TestARefusedRaiseRecordsNothingAndLeavesTheSlotOpen(t *testing.T) {
	m := pendingApproval(t, 1)
	raised := approve("sara", lead)
	raised.Change = map[string]any{amountField: 1200.0}
	if _, err := m.AnswerApproval("ap", raised); !errors.Is(err, store.ErrRaised) {
		t.Fatalf("got %v, want ErrRaised", err)
	}
	pending, err := m.PendingApprovals()
	if err != nil || len(pending) != 1 || len(pending[0].Answers) != 0 {
		t.Fatalf("got %+v, %v, want one approval with no answers", pending, err)
	}
	lowered := approve("sara", lead)
	lowered.Change = map[string]any{amountField: 120.0}
	if _, err := m.AnswerApproval("ap", lowered); err != nil {
		t.Errorf("the slot stayed closed: %v", err)
	}
}

func answerWith(by string, change map[string]any) store.Answer {
	return store.Answer{By: by, Decision: store.ApprovalApproved, Change: change, Revision: 1}
}

// @obligation AC-28
func TestAChangeInvalidatesEarlierApprovalsOnlyWhenItChangesSomething(t *testing.T) {
	lowered := map[string]any{amountField: 120.0}
	cases := []struct {
		name     string
		first    map[string]any
		second   map[string]any
		status   string
		answers  int
		reopened int
	}{
		{"no change after no change", nil, nil, store.ApprovalApproved, 2, 0},
		{"no change after a change", lowered, nil, store.ApprovalApproved, 2, 0},
		{"the same value again", lowered, map[string]any{amountField: 120.0}, store.ApprovalApproved, 2, 0},
		{"the proposed value, given as a change", nil, map[string]any{amountField: 140.0}, store.ApprovalApproved, 2, 0},
		{"the same value as a whole number", lowered, map[string]any{amountField: 120}, store.ApprovalApproved, 2, 0},
		{"a new value after none", nil, lowered, store.ApprovalPending, 1, 1},
		{"a new value after another", lowered, map[string]any{amountField: 90.0}, store.ApprovalPending, 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := pendingApproval(t, 2)
			first, err := m.AnswerApproval("ap", answerWith("sara", tc.first))
			if err != nil {
				t.Fatalf("first: %v", err)
			}
			second := answerWith("bo", tc.second)
			second.Revision = first.Revision
			got, err := m.AnswerApproval("ap", second)
			if err != nil {
				t.Fatalf("second: %v", err)
			}
			if got.Status != tc.status || len(got.Answers) != tc.answers || len(got.Reopened) != tc.reopened {
				t.Errorf("got %+v, want status %s, %d answers, %d reopened", got, tc.status, tc.answers, tc.reopened)
			}
		})
	}
}

func TestTheEarlierApproverCanApproveTheChangedValueAgain(t *testing.T) {
	m := pendingApproval(t, 2)
	if _, err := m.AnswerApproval("ap", answerWith("sara", nil)); err != nil {
		t.Fatalf("first: %v", err)
	}
	if _, err := m.AnswerApproval("ap", answerWith("bo", map[string]any{amountField: 90.0})); err != nil {
		t.Fatalf("change: %v", err)
	}
	again := answerWith("sara", nil)
	again.Revision = 2
	got, err := m.AnswerApproval("ap", again)
	if err != nil {
		t.Fatalf("again: %v", err)
	}
	if got.Status != store.ApprovalApproved || len(got.Reopened) != 0 {
		t.Errorf("got %+v, want approved with nothing reopened", got)
	}
}

func TestADeclineWithAChangeDeclinesAndReopensNothing(t *testing.T) {
	m := pendingApproval(t, 2)
	if _, err := m.AnswerApproval("ap", answerWith("sara", nil)); err != nil {
		t.Fatalf("first: %v", err)
	}
	got, err := m.AnswerApproval("ap", store.Answer{
		By: "bo", Decision: store.ApprovalDeclined, Change: map[string]any{amountField: 90.0}, Revision: 1,
	})
	if err != nil {
		t.Fatalf("decline: %v", err)
	}
	if got.Status != store.ApprovalDeclined || len(got.Reopened) != 0 {
		t.Errorf("got %+v, want declined with nothing reopened", got)
	}
}

func twoFieldApproval(t *testing.T) *memory.Store {
	t.Helper()
	m := memory.New()
	err := m.CreateApproval(store.Approval{
		ID: "ap", Approvers: []string{lead, finance}, Count: 2, Status: store.ApprovalPending,
		CanChange: []string{amountField, noteField},
		Proposed:  map[string]any{amountField: 140.0, noteField: noteText},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return m
}

func TestTheAgreedValuesOutliveAReopening(t *testing.T) {
	m := twoFieldApproval(t)
	if _, err := m.AnswerApproval("ap", answerWith("sara", map[string]any{amountField: 90.0})); err != nil {
		t.Fatalf("first: %v", err)
	}
	change := answerWith("bo", map[string]any{noteField: "other"})
	change.Revision = 2
	reopened, err := m.AnswerApproval("ap", change)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if len(reopened.Reopened) != 1 || len(reopened.Answers) != 1 {
		t.Errorf("got %+v, want the first approval voided", reopened)
	}
	if reopened.Agreed[amountField] != 90.0 || reopened.Agreed[noteField] != "other" {
		t.Errorf("got %v, want both changes kept", reopened.Agreed)
	}
	reopened.Agreed[amountField] = 1.0
	again := answerWith("sara", map[string]any{amountField: 90.0})
	again.Revision = 3
	got, err := m.AnswerApproval("ap", again)
	if err != nil {
		t.Fatalf("again: %v", err)
	}
	if got.Status != store.ApprovalApproved || len(got.Reopened) != 0 {
		t.Errorf("got %+v, want the kept value to count as no change", got)
	}
}

func TestADeclinedChangeIsNotAgreed(t *testing.T) {
	m := twoFieldApproval(t)
	got, err := m.AnswerApproval("ap", store.Answer{
		By: saraName, Decision: store.ApprovalDeclined, Change: map[string]any{amountField: 90.0}, Revision: 1,
	})
	if err != nil {
		t.Fatalf("decline: %v", err)
	}
	if len(got.Agreed) != 0 {
		t.Errorf("got %v, want nothing agreed", got.Agreed)
	}
}

func TestAnAnswerMustNameTheRevisionOfTheValuesAsTheyStand(t *testing.T) {
	cases := []struct {
		name     string
		revision int
		want     error
	}{
		{"none", 0, store.ErrStaleRevision},
		{"before the change", 1, store.ErrStaleRevision},
		{"not reached yet", 3, store.ErrStaleRevision},
		{"as they stand", 2, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := pendingApproval(t, 2)
			if _, err := m.AnswerApproval("ap", answerWith(saraName, map[string]any{amountField: 90.0})); err != nil {
				t.Fatalf("change: %v", err)
			}
			answer := answerWith("bo", nil)
			answer.Revision = tc.revision
			got, err := m.AnswerApproval("ap", answer)
			if !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
			if tc.want != nil && got.ID != "" {
				t.Errorf("got %+v, want nothing back from a refusal", got)
			}
		})
	}
}

func TestOnlyAChangeToAValueMovesTheRevisionOn(t *testing.T) {
	m := pendingApproval(t, 2)
	got, err := m.AnswerApproval("ap", answerWith(saraName, map[string]any{amountField: 140.0}))
	if err != nil {
		t.Fatalf("the proposed value again: %v", err)
	}
	if got.Revision != 1 {
		t.Errorf("got revision %d, want 1: nothing changed", got.Revision)
	}
	m = pendingApproval(t, 2)
	declined := answerWith(saraName, map[string]any{amountField: 90.0})
	declined.Decision = store.ApprovalDeclined
	got, err = m.AnswerApproval("ap", declined)
	if err != nil {
		t.Fatalf("decline: %v", err)
	}
	if got.Revision != 1 {
		t.Errorf("got revision %d, want 1: a decline agrees nothing", got.Revision)
	}
}

func TestAChangeMustLieBetweenZeroAndWhatWasProposed(t *testing.T) {
	cases := []struct {
		name     string
		baseline float64
		value    any
		want     error
	}{
		{"zero", 140.0, 0.0, nil},
		{"zero as a whole number", 140.0, 0, nil},
		{"below zero", 140.0, -5000.0, store.ErrRaised},
		{"a little below zero", 140.0, -0.01, store.ErrRaised},
		{"a negative baseline may come towards zero", -50.0, -40.0, nil},
		{"a negative baseline may reach zero", -50.0, 0.0, nil},
		{"a negative baseline may not grow away from zero", -50.0, -60.0, store.ErrRaised},
		{"a negative baseline may not cross zero", -50.0, 10.0, store.ErrRaised},
		{"a zero baseline may stay", 0.0, 0.0, nil},
		{"a zero baseline may not go below", 0.0, -1.0, store.ErrRaised},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := memory.New()
			err := m.CreateApproval(store.Approval{
				ID: "ap", Approvers: []string{lead}, Count: 1, Status: store.ApprovalPending,
				CanChange: []string{amountField}, Proposed: map[string]any{amountField: tc.baseline},
			})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			answer := answerWith(saraName, map[string]any{amountField: tc.value})
			if _, err := m.AnswerApproval("ap", answer); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func textApproval(t *testing.T, baseline any) *memory.Store {
	t.Helper()
	m := memory.New()
	err := m.CreateApproval(store.Approval{
		ID: "ap", Approvers: []string{lead}, Count: 1, Status: store.ApprovalPending,
		CanChange: []string{amountField, unseenField}, Proposed: map[string]any{amountField: baseline},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return m
}

func TestANumberHeldAsTextPassesTheSameLimit(t *testing.T) {
	cases := []struct {
		name     string
		baseline any
		value    any
		want     error
	}{
		{"lowered", moneyText, "90.00", nil},
		{"the same", moneyText, moneyText, nil},
		{"to zero", moneyText, "0", nil},
		{"raised", moneyText, "1200.00", store.ErrRaised},
		{"below zero", moneyText, "-5000.00", store.ErrRaised},
		{"with a thousands comma", moneyText, formattedMoney, store.ErrRaised},
		{"with a currency", moneyText, "EUR 90.00", store.ErrRaised},
		{"written as an exponent", moneyText, "1e1", store.ErrRaised},
		{"written in hex", moneyText, "0x10", store.ErrRaised},
		{"not a number at all", moneyText, "NaN", store.ErrRaised},
		{"padded", moneyText, " 90", store.ErrRaised},
		{"plain text", moneyText, "a lot", store.ErrRaised},
		{"a number in place of the text", moneyText, 90.0, store.ErrRaised},
		{"null", moneyText, nil, store.ErrRaised},
		{"a boolean", moneyText, true, store.ErrRaised},
		{"a formatted baseline gives no limit", formattedMoney, "90.00", store.ErrRaised},
		{"a baseline with a currency gives no limit", "EUR 140", "90", store.ErrRaised},
		{"text with no digit keeps the old rule", "open", "done", nil},
		{"digit text over text with no digit keeps the old rule", "open", "room 12", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			answer := answerWith(saraName, map[string]any{amountField: tc.value})
			if _, err := textApproval(t, tc.baseline).AnswerApproval("ap", answer); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestDigitsWithNothingToCompareThemToAreRefused(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  error
	}{
		{"numeric text", "1200.00", store.ErrRaised},
		{"formatted numeric text", formattedMoney, store.ErrRaised},
		{"text with no digit", "fine", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			answer := answerWith(saraName, map[string]any{unseenField: tc.value})
			if _, err := textApproval(t, "1").AnswerApproval("ap", answer); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

// @obligation AC-37
func TestDigitsOverAnObjectOrAListBaselineAreRefused(t *testing.T) {
	object := map[string]any{"value": 140.0, currencyField: "EUR"}
	list := []any{140.0}
	cases := []struct {
		name     string
		baseline any
		value    any
		want     error
	}{
		{"digits over an object", object, "9999", store.ErrRaised},
		{"digits over a list", list, "9999", store.ErrRaised},
		{"formatted digits over an object", object, formattedMoney, store.ErrRaised},
		{"text with no digit over an object", object, "fine", nil},
		{"digits over text with no digit", "closed", "9999", nil},
		{"digits over a boolean", true, "9999", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			answer := answerWith(saraName, map[string]any{amountField: tc.value})
			if _, err := textApproval(t, tc.baseline).AnswerApproval("ap", answer); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAnApprovalKeepsItsFailedStepsApartFromTheCaller(t *testing.T) {
	s := memory.New()
	failed := []store.FailedStep{{Path: "screen", Error: "down"}}
	if err := s.CreateApproval(store.Approval{
		ID: "a", Approvers: []string{lead}, Count: 1, Status: store.ApprovalPending, FailedSteps: failed,
	}); err != nil {
		t.Fatalf("creating: %v", err)
	}
	failed[0].Path = "changed"
	pending, err := s.PendingApprovals()
	if err != nil || len(pending) != 1 {
		t.Fatalf("got %v, %v, want one approval", pending, err)
	}
	if got := pending[0].FailedSteps[0].Path; got != "screen" {
		t.Errorf("got %s, want the path as it was recorded", got)
	}
}

func timedApproval(t *testing.T, deadline time.Time) *memory.Store {
	t.Helper()
	m := memory.New()
	err := m.CreateApproval(store.Approval{
		ID: "ap", Approvers: []string{lead}, Count: 1, CanChange: []string{amountField}, Status: store.ApprovalPending,
		Proposed: map[string]any{amountField: 140.0}, ExpiresAt: deadline,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return m
}

func answerAt(at time.Time) store.Answer {
	return store.Answer{By: saraName, Decision: store.ApprovalApproved, Revision: 1, At: at}
}

func TestAnAnswerOnlyCountsBeforeTheDeadline(t *testing.T) {
	deadline := time.UnixMilli(1000)
	cases := []struct {
		name string
		at   time.Time
		want error
	}{
		{"before", deadline.Add(-time.Millisecond), nil},
		{"at exactly", deadline, store.ErrApprovalExpired},
		{"after", deadline.Add(time.Millisecond), store.ErrApprovalExpired},
		{"naming no time", time.Time{}, store.ErrApprovalExpired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := timedApproval(t, deadline)
			if _, err := m.AnswerApproval("ap", answerAt(tc.at)); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestTheDeadlineRefusalWinsOverEveryOtherCheckButAnEarlierAnswer(t *testing.T) {
	deadline := time.UnixMilli(1000)
	late := answerAt(deadline)
	stale := late
	stale.Revision = 7
	raised := late
	raised.Change = map[string]any{amountField: 99999.0}
	for name, answer := range map[string]store.Answer{"a stale revision": stale, "a raised amount": raised} {
		t.Run(name, func(t *testing.T) {
			m := timedApproval(t, deadline)
			if _, err := m.AnswerApproval("ap", answer); !errors.Is(err, store.ErrApprovalExpired) {
				t.Errorf("got %v, want ErrApprovalExpired", err)
			}
		})
	}
	m := timedApproval(t, deadline)
	if _, err := m.AnswerApproval("ap", answerAt(time.UnixMilli(1))); err != nil {
		t.Fatalf("in time: %v", err)
	}
	if _, err := m.AnswerApproval("ap", late); !errors.Is(err, store.ErrAlreadyAnswered) {
		t.Errorf("got %v, want ErrAlreadyAnswered", err)
	}
}

func TestExpiringMovesAPendingApprovalOnceWhenItsTimeHasCome(t *testing.T) {
	deadline := time.UnixMilli(1000)
	m := timedApproval(t, deadline)
	if _, moved, err := m.ExpireApproval("ap", time.UnixMilli(999)); moved || err != nil {
		t.Fatalf("early: moved %v, err %v", moved, err)
	}
	expired, moved, err := m.ExpireApproval("ap", deadline)
	if !moved || err != nil || expired.Status != store.ApprovalExpired {
		t.Fatalf("got %v, moved %v, err %v", expired.Status, moved, err)
	}
	if _, moved, _ := m.ExpireApproval("ap", deadline); moved {
		t.Errorf("the second expiry moved it again")
	}
	if _, err := m.AnswerApproval("ap", answerAt(time.UnixMilli(1))); !errors.Is(err, store.ErrApprovalExpired) {
		t.Errorf("got %v, want ErrApprovalExpired whatever time it names", err)
	}
	if pending, _ := m.PendingApprovals(); len(pending) != 0 {
		t.Errorf("got %d pending, want none", len(pending))
	}
}

func TestExpiringNeedsAKnownApprovalWithADeadline(t *testing.T) {
	m := pendingApproval(t, 1)
	if _, moved, err := m.ExpireApproval("ap", time.UnixMilli(1)); moved || err != nil {
		t.Errorf("no deadline: moved %v, err %v", moved, err)
	}
	if _, _, err := m.ExpireApproval("nope", time.UnixMilli(1)); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}
