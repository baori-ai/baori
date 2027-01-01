package conformance

import (
	"errors"
	"reflect"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func kinds(t suite.T, h Harness) {
	t.Helper()
	t.Run("1 AC-1 a run round-trips with its plan and lists by status oldest first", func(t suite.T) {
		runsRoundTrip(t, fresh(t, h))
	})
	t.Run("2 AC-1 step results round-trip in the order first saved", func(t suite.T) { stepsRoundTrip(t, fresh(t, h)) })
	t.Run("3 AC-1 operations round-trip and unresolved lists the sent ones", func(t suite.T) {
		opsRoundTrip(t, fresh(t, h))
	})
	t.Run("4 AC-1 an approval round-trips with its digest and revision", func(t suite.T) {
		approvalRoundTrip(t, fresh(t, h))
	})
	t.Run("5 AC-1 cards and the outbox round-trip", func(t suite.T) { cardsRoundTrip(t, fresh(t, h)) })
	t.Run("6 AC-1 subject tags list the runs about a subject once", func(t suite.T) { tagsRoundTrip(t, fresh(t, h)) })
	t.Run("7 AC-1 a missing run or approval is not found", func(t suite.T) { missing(t, fresh(t, h)) })
	t.Run("43 B9 AC-32 one step is read by its run and path alone", func(t suite.T) { stepByKey(t, fresh(t, h)) })
	t.Run("44 B6 AC-33 a done operation keeps its answer until the run's content is erased", func(t suite.T) {
		keptAnswer(t, fresh(t, h))
	})
}

func keptAnswer(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	op := store.Operation{
		ID: opID, RunID: "r1", Path: "orders/o-1.create", Attempt: 1, Digest: "d", Status: store.OpPending,
	}
	must(t, s.CreateOperation(op))
	must(t, s.UpdateOperation(opID, store.Outcome{Status: store.OpDone, Answer: []byte(`{"record":"r-1"}`)}))
	var settled *store.SettledOperation
	if err := s.CreateOperation(op); !errors.As(err, &settled) || string(settled.Operation.Answer) != `{"record":"r-1"}` {
		t.Fatalf("an item that runs again met %v", err)
	}
	must(t, s.EraseContent("r1"))
	if err := s.CreateOperation(op); !errors.As(err, &settled) || settled.Operation.Answer != nil {
		t.Fatalf("after the erase the operation still answers %v", err)
	}
}

func stepByKey(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	a := store.StepResult{Status: "waiting", Attempt: 2, Output: map[string]any{"checkAt": "x"}, Started: noon()}
	must(t, s.SaveStep("r1", "b", store.StepResult{Status: stepDone, Attempt: 1, Started: noon()}))
	must(t, s.SaveStep("r1", "a", a))
	got, err := s.Step("r1", "a")
	a.Path = "a"
	if err != nil || !reflect.DeepEqual(got, a) {
		t.Fatalf("the step came back as %+v (%v), want %+v", got, err, a)
	}
	if _, err := s.Step("r1", "c"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a missing step gave %v", err)
	}
	if _, err := s.Step("nope", "a"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a step of a missing run gave %v", err)
	}
}

func runsRoundTrip(t suite.T, s store.Store) {
	t.Helper()
	first, second := runOf("r1", noon()), runOf("r2", noon().Add(time.Second))
	must(t, s.CreateRun(first))
	must(t, s.CreateRun(second))
	second.Status, second.Result = store.RunCompleted, map[string]any{"ok": true}
	must(t, s.UpdateRun(second))
	got, _, err := s.LoadRun("r2")
	if err != nil || !reflect.DeepEqual(got, second) {
		t.Fatalf("the run came back as %+v (%v), want %+v", got, err, second)
	}
	all, err := s.Runs("")
	if err != nil || len(all) != 2 || all[0].ID != "r1" || all[1].ID != "r2" {
		t.Fatalf("all runs are %+v (%v)", all, err)
	}
	running, err := s.Runs(store.RunRunning)
	if err != nil || len(running) != 1 || running[0].ID != "r1" {
		t.Fatalf("the running runs are %+v (%v)", running, err)
	}
}

func stepsRoundTrip(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	b := store.StepResult{Status: stepDone, Attempt: 1, Output: map[string]any{"n": 1.0}, Started: noon()}
	a := store.StepResult{Status: "waiting", Attempt: 1, Awaiting: approvalID, Started: noon()}
	must(t, s.SaveStep("r1", "b", b))
	must(t, s.SaveStep("r1", "a", a))
	a.Status = stepDone
	must(t, s.SaveStep("r1", "a", a))
	_, steps, err := s.LoadRun("r1")
	b.Path, a.Path = "b", "a"
	if err != nil || !reflect.DeepEqual(steps, []store.StepResult{b, a}) {
		t.Fatalf("the steps came back as %+v (%v)", steps, err)
	}
	if err := s.SaveStep("nope", "a", a); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a step of a missing run gave %v", err)
	}
}

func opsRoundTrip(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	op := store.Operation{
		ID: opID, RunID: "r1", Path: sendPath, Attempt: 1, Tool: agentName, Digest: "d", Status: store.OpPending,
		Key: []string{orderID}, Created: noon(),
	}
	must(t, s.CreateOperation(op))
	op.Attempt, op.Status = 2, store.OpSent
	must(t, s.CreateOperation(op))
	got, err := s.Unresolved("r1")
	if err != nil || !reflect.DeepEqual(got, []store.Operation{op}) {
		t.Fatalf("unresolved gave %+v (%v)", got, err)
	}
	if one, err := s.Operation(opID); err != nil || !reflect.DeepEqual(one, op) {
		t.Fatalf("the operation reads as %+v (%v)", one, err)
	}
	if _, err := s.Operation("nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a missing operation read gave %v", err)
	}
	changed := op
	changed.Digest = "other"
	if err := s.CreateOperation(changed); !errors.Is(err, store.ErrDigestChanged) {
		t.Fatalf("a changed digest gave %v", err)
	}
	must(t, s.UpdateOperation(opID, store.Outcome{Status: store.OpDone}))
	if err := s.UpdateOperation(opID, store.Outcome{Status: store.OpFailed}); !errors.Is(err, store.ErrSettled) {
		t.Fatalf("a second settlement gave %v", err)
	}
	if err := s.CreateOperation(op); !errors.Is(err, store.ErrSettled) {
		t.Fatalf("a new attempt after done gave %v", err)
	}
	if err := s.UpdateOperation("nope", store.Outcome{}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a missing operation gave %v", err)
	}
}

func approvalRoundTrip(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	asked := approvalOf(approvalID, "r1")
	must(t, s.CreateApproval(asked))
	if err := s.CreateApproval(asked); !errors.Is(err, store.ErrExists) {
		t.Fatalf("a second approval under one id gave %v", err)
	}
	got, err := s.Approval(approvalID)
	asked.Revision = 1
	asked.Answers = []store.Answer{}
	if err != nil || !reflect.DeepEqual(got, asked) {
		t.Fatalf("the approval came back as %+v (%v), want %+v", got, err, asked)
	}
	answer := answerOf("ann")
	answer.Change = map[string]any{amountField: 30.0}
	answered, err := s.AnswerApproval(approvalID, answer)
	if err != nil || answered.Status != store.ApprovalApproved || answered.Revision != 2 {
		t.Fatalf("the answer gave %+v (%v)", answered, err)
	}
	pending, err := s.PendingApprovals()
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after the answer is %+v (%v)", pending, err)
	}
}

func cardsRoundTrip(t suite.T, s store.Store) {
	t.Helper()
	card := store.Card{ApprovalID: approvalID, Connection: "slack", Channel: "#ops", Ref: "m1", Revision: 1, State: "open"}
	must(t, s.SaveCard(card))
	card.State, card.Nudged = store.CardAnswered, []string{store.NudgeRemind}
	must(t, s.SaveCard(card))
	later := card
	later.Revision, later.State, later.Nudged = 2, store.CardOpen, nil
	must(t, s.SaveCard(later))
	cards, err := s.Cards(approvalID)
	if err != nil || !reflect.DeepEqual(cards, []store.Card{card, later}) {
		t.Fatalf("the cards came back as %+v (%v)", cards, err)
	}
	message := store.Message{RunID: "r1", Path: "tell", Channel: "email", To: "a@b.c", Text: "hi", Created: noon()}
	must(t, s.SaveOutbox(message))
	outbox, err := s.Outbox()
	if err != nil || !reflect.DeepEqual(outbox, []store.Message{message}) {
		t.Fatalf("the outbox came back as %+v (%v)", outbox, err)
	}
}

func tagsRoundTrip(t suite.T, s store.Store) {
	t.Helper()
	must(t, s.CreateRun(runOf("r1", noon())))
	must(t, s.CreateRun(runOf("r2", noon().Add(time.Second))))
	for _, id := range []string{"r2", "r1", "r2"} {
		must(t, s.TagSubject(id, "customer:d1"))
	}
	runs, err := s.RunsAbout("customer:d1")
	if err != nil || len(runs) != 2 || runs[0].ID != "r1" || runs[1].ID != "r2" {
		t.Fatalf("the runs about the subject are %+v (%v)", runs, err)
	}
	if err := s.TagSubject("nope", "customer:d1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("tagging a missing run gave %v", err)
	}
}

func missing(t suite.T, s store.Store) {
	t.Helper()
	if _, _, err := s.LoadRun("nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a missing run gave %v", err)
	}
	if err := s.UpdateRun(runOf("nope", noon())); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("updating a missing run gave %v", err)
	}
	if _, err := s.Approval("nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a missing approval gave %v", err)
	}
	if _, err := s.AnswerApproval("nope", answerOf("ann")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("answering a missing approval gave %v", err)
	}
	if _, _, err := s.ExpireApproval("nope", noon()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expiring a missing approval gave %v", err)
	}
	if _, _, err := s.NudgeApproval("nope", noon()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("nudging a missing approval gave %v", err)
	}
	if _, err := s.Events("nope", 0); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("events of a missing run gave %v", err)
	}
	if _, err := s.AppendEvent("nope", store.Event{}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("appending to a missing run gave %v", err)
	}
	if err := s.EraseContent("nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("erasing a missing run gave %v", err)
	}
}
