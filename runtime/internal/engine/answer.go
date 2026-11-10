package engine

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrNotParked means a run has no write waiting for a person to settle it.
var ErrNotParked = errors.New("the run is not parked on an unknown write")

// Answer takes one person's answer. The store's compare-and-set makes it single-use; the name is recorded as given and
// marked unverified. The answer that completes the approval resumes the run, and only that answer can.
func (e *Engine) Answer(approvalID string, answer store.Answer) (store.Approval, error) {
	given := answer
	given.Unverified = true
	given.At = e.options.Clock.Now()
	approval, err := e.options.Store.AnswerApproval(approvalID, given)
	if errors.Is(err, store.ErrApprovalExpired) {
		return store.Approval{}, e.refuseLate(approvalID, given.At, err)
	}
	if err != nil {
		return store.Approval{}, fmt.Errorf("answering: %w", err)
	}
	if err := e.recordAnswer(approval); err != nil {
		return approval, err
	}
	if approval.Status != store.ApprovalPending {
		e.resume(approval.RunID)
	}
	return approval, nil
}

func (e *Engine) recordAnswer(approval store.Approval) error {
	defer e.lockRun(approval.RunID)()
	r, err := e.load(approval.RunID)
	if err != nil {
		return err
	}
	saved, found := r.result(approval.Path)
	if !found {
		return fmt.Errorf("run %s has no step at %s: %w", approval.RunID, approval.Path, store.ErrNotFound)
	}
	a := r.atPath(approval.Path, saved)
	r.custom(a, events.NameApprovalAnswered, answeredValue(approval))
	if len(approval.Reopened) > 0 {
		r.tellChannels(a, a.step.Via, "A value changed, approve again: "+approvalText(a))
	}
	if approval.Status != store.ApprovalPending {
		saved.Answered = &approval
		r.save(approval.Path, saved)
	}
	return r.failed()
}

func answeredValue(approval store.Approval) map[string]any {
	last := approval.Answers[len(approval.Answers)-1]
	value := map[string]any{
		keyApproval: approval.ID, "decision": last.Decision, "by": last.By,
		"received": len(approval.Answers), "needed": approval.Count,
	}
	if last.Via != "" {
		value["via"] = last.Via
	}
	if len(last.Change) > 0 {
		value["change"] = last.Change
	}
	if last.Comment != "" {
		value["comment"] = last.Comment
	}
	return value
}

// ParkedWrite is what a person needs to know to settle an unknown write.
type ParkedWrite struct {
	RunID       string   `json:"runId"`
	Step        string   `json:"step"`
	Tool        string   `json:"tool"`
	OperationID string   `json:"operationId"`
	Key         []string `json:"key,omitempty"`
	Unknown     string   `json:"unknown"`
}

// Parked lists the unknown writes of every parked run.
func (e *Engine) Parked() ([]ParkedWrite, error) {
	runs, err := e.options.Store.Runs(store.RunParked)
	if err != nil {
		return nil, fmt.Errorf("listing parked runs: %w", err)
	}
	parked := []ParkedWrite{}
	for _, run := range runs {
		ops, err := e.options.Store.Unresolved(run.ID)
		if err != nil {
			return nil, fmt.Errorf("listing the writes of run %s: %w", run.ID, err)
		}
		for _, op := range ops {
			parked = append(parked, ParkedWrite{
				RunID: run.ID, Step: op.Path, Tool: op.Tool, OperationID: op.ID, Key: op.Key,
				Unknown: "whether " + op.Tool + " took effect: it was sent and no answer came back",
			})
		}
	}
	return parked, nil
}

// Settlement is a person's word on an unknown write. The guard never sends the write again.
type Settlement struct {
	OperationID string
	Happened    bool
	By          string
}

// Settle records a person's word on the unknown write they named and carries the run on: from the next step when the
// write happened, as a failure with no fallback when it did not. Because the write is named, a repeated settlement is
// refused and cannot land on another one.
func (e *Engine) Settle(runID string, settlement Settlement) (store.Operation, error) {
	op, err := e.settleLocked(runID, settlement)
	if err != nil {
		return store.Operation{}, err
	}
	e.resume(runID)
	return op, nil
}

func (e *Engine) settleLocked(runID string, settlement Settlement) (store.Operation, error) {
	defer e.lockRun(runID)()
	r, err := e.load(runID)
	if err != nil {
		return store.Operation{}, err
	}
	if r.run.Status != store.RunParked {
		return store.Operation{}, fmt.Errorf("run %s: %w", runID, ErrNotParked)
	}
	ops, err := e.options.Store.Unresolved(runID)
	if err != nil {
		return store.Operation{}, fmt.Errorf("listing the writes of run %s: %w", runID, err)
	}
	at := slices.IndexFunc(ops, func(op store.Operation) bool { return op.ID == settlement.OperationID })
	if at < 0 {
		return store.Operation{}, fmt.Errorf("run %s has no unknown write %q: %w",
			runID, settlement.OperationID, ErrNotParked)
	}
	op := ops[at]
	outcome := settledOutcome(settlement)
	if err := e.options.Store.UpdateOperation(op.ID, store.Outcome{Status: outcome}); err != nil {
		return store.Operation{}, fmt.Errorf("settling the write: %w", err)
	}
	r.finishSettled(op, outcome, settlement)
	return op, r.failed()
}

func settledOutcome(settlement Settlement) string {
	if settlement.Happened {
		return store.OpDone
	}
	return store.OpFailed
}

func (r *runner) finishSettled(op store.Operation, outcome string, settlement Settlement) {
	saved, _ := r.result(op.Path)
	a := r.atPath(op.Path, saved)
	r.emit(a, events.Event{
		Type: events.TypeCustom, Name: events.NameWriteReconciled, By: settlement.By,
		Value: map[string]any{
			keyStep: ref(a), keyOperation: op.ID, keyDigest: op.Digest,
			keyOutcome: outcome, "resolvedBy": "person", keyAttempt: op.Attempt,
		},
	})
	res := saved
	res.Status = events.StatusDone
	res.Error = ""
	res.Output = map[string]any{"settledBy": settlement.By, "happened": settlement.Happened}
	if !settlement.Happened {
		res.Status = events.StatusFailed
		res.Output = nil
		res.Error = "the write did not happen, " + settlement.By + " said so"
		res.NoFallback = true
	}
	r.complete(a, res)
	r.setStatus(store.RunRunning)
}

// ErrMovedOn means a budget answer came after the run already moved on: it was raised, stopped or never parked.
var ErrMovedOn = errors.New("the run already moved on")

// ErrRaise means a raise was refused: not above the spend so far, or above the highest limit the agent allows.
var ErrRaise = errors.New("the raise was refused")

// BudgetAnswer is a person's word on a run parked at its budget: a new limit, or stop.
type BudgetAnswer struct {
	Raise float64
	Stop  bool
	By    string
}

// AnswerBudget raises the limit of a run parked at its budget and resumes the step it parked on, or stops the run.
// The first answer wins: a later one is told the run already moved on. It never answers or changes an approval.
func (e *Engine) AnswerBudget(runID string, answer BudgetAnswer) error {
	resumed, err := e.answerBudgetLocked(runID, answer)
	if err != nil {
		return err
	}
	if resumed {
		e.resume(runID)
	}
	return nil
}

func (e *Engine) answerBudgetLocked(runID string, answer BudgetAnswer) (bool, error) {
	defer e.lockRun(runID)()
	r, err := e.load(runID)
	if err != nil {
		return false, err
	}
	path, parked := r.parkedStep()
	if r.run.Status != store.RunWaiting || r.run.Reason != store.ReasonBudget || !parked {
		return false, fmt.Errorf("run %s: %w", runID, ErrMovedOn)
	}
	saved, _ := r.result(path)
	a := r.atPath(path, saved)
	if answer.Stop {
		r.stopAtBudget(a, answer.By, answer.By+" stopped the run at its budget")
		return false, r.failed()
	}
	if err := r.raise(a, saved.Parked, saved.ParkedField, answer); err != nil {
		return false, err
	}
	return true, r.failed()
}

// parkedStep finds the AI step the run parked on.
func (r *runner) parkedStep() (string, bool) {
	for path, res := range r.saved {
		if res.Status == events.StatusWaiting && res.Parked != "" {
			return path, true
		}
	}
	return "", false
}

// raise checks a new limit against the spend so far and the park setting's most, records it with budget.raised and
// sets the parked step to run again.
func (r *runner) raise(a at, envelope, reached string, answer BudgetAnswer) error {
	limit := r.top.Budget.Run
	spent := r.ledger.Spent()
	if envelope == ledger.EnvelopeMonth {
		limit = r.top.Budget.Month
		if total, err := r.e.options.Spend.Month(r.top.Agent, store.MonthOf(r.e.options.Clock.Now())); err == nil {
			spent = total.Cost
		}
	}
	field, old, used, most := fieldOf(limit, reached, spent, r.top.Budget.Park.Most)
	if answer.Raise <= used || answer.Raise > most {
		return fmt.Errorf("%w: a new %s limit must be above the %s spent so far and at most %s, the highest this "+
			"agent allows", ErrRaise, field, ledger.Trim(used), ledger.Trim(most))
	}
	r.append(events.Event{Type: events.TypeCustom, Name: events.NameBudgetRaised, By: answer.By, Value: map[string]any{
		keyStep: ref(a), "by": answer.By, "envelope": envelope, "field": field, "old": old, "new": answer.Raise,
	}}, r.stepTrace(a))
	if r.run.Raised == nil {
		r.run.Raised = map[string]*plan.Envelope{}
	}
	r.run.Raised[envelope] = withField(limit, field, answer.Raise)
	r.save(a.path, store.StepResult{Status: store.StepRunning, Cost: r.savedCost(a.path), Resumed: true})
	r.run.Reason, r.run.ParkedAt = "", time.Time{}
	r.setStatus(store.RunRunning)
	return nil
}

// stopAtBudget ends a parked run as stopped, with budget.stopped naming who stopped it.
func (r *runner) stopAtBudget(a at, by, sentence string) {
	r.custom(a, events.NameBudgetStopped, map[string]any{
		keyStep: ref(a), keyReason: sentence, "by": by, keyRunTotal: orNone(r.ledger.Spent()), keyBudget: r.top.Budget.Run,
	})
	r.complete(a, store.StepResult{Status: events.StatusStopped, Attempt: 1, Error: sentence})
	r.run.Reason, r.run.ParkedAt = "", time.Time{}
	r.endWithOutcome(flow{kind: flowStop, stoppedBy: ref(a), message: sentence}, nil)
}

// fieldOf names the field a raise changes, the one the run reached, or money when that is not known and the envelope
// has it, with its limit, what is spent and the most.
func fieldOf(
	limit *plan.Envelope, reached string, spent *events.Cost, most *plan.Envelope,
) (string, float64, float64, float64) {
	if limit.Money != nil && reached != ledger.FieldTokens {
		var used float64
		if spent != nil && spent.Money != nil {
			used = spent.Money.Amount
		}
		var top float64
		if most != nil && most.Money != nil {
			top = most.Money.Amount
		}
		return ledger.FieldMoney, limit.Money.Amount, used, top
	}
	used := 0
	if spent != nil {
		used = spent.TokensIn + spent.TokensOut
	}
	top := 0
	if most != nil {
		top = most.Tokens
	}
	return ledger.FieldTokens, float64(limit.Tokens), float64(used), float64(top)
}

func withField(limit *plan.Envelope, field string, value float64) *plan.Envelope {
	next := *limit
	if field == ledger.FieldMoney {
		next.Money = &plan.Money{Amount: value, Currency: limit.Money.Currency}
		return &next
	}
	next.Tokens = int(value)
	return &next
}

// raised lays the limits a person raised over the plan's budget.
func raised(budget *plan.Budget, by map[string]*plan.Envelope) *plan.Budget {
	if budget == nil || len(by) == 0 {
		return budget
	}
	next := *budget
	if run, ok := by[ledger.EnvelopeRun]; ok {
		next.Run = run
	}
	if month, ok := by[ledger.EnvelopeMonth]; ok {
		next.Month = month
	}
	return &next
}

// stopUnanswered stops every run parked at its budget that nobody answered within the park setting's wait.
func (e *Engine) stopUnanswered(now time.Time) error {
	runs, err := e.options.Store.Runs(store.RunWaiting)
	if err != nil {
		return fmt.Errorf("listing the waiting runs: %w", err)
	}
	found := []error{}
	for _, run := range runs {
		if run.Reason == store.ReasonBudget {
			found = append(found, e.stopIfDue(run.ID, now))
		}
	}
	return errors.Join(found...)
}

func (e *Engine) stopIfDue(runID string, now time.Time) error {
	defer e.lockRun(runID)()
	r, err := e.load(runID)
	if err != nil {
		return err
	}
	path, parked := r.parkedStep()
	if !parked || r.top.Budget == nil || r.top.Budget.Park == nil || r.run.Reason != store.ReasonBudget ||
		now.Before(r.run.ParkedAt.Add(r.top.Budget.Park.Wait.Value)) {
		return nil
	}
	saved, _ := r.result(path)
	r.stopAtBudget(r.atPath(path, saved), "the budget", fmt.Sprintf("nobody raised the budget within %s, so the "+
		"budget stopped the run", r.top.Budget.Park.Wait.Text))
	return r.failed()
}

func (r *runner) savedCost(path string) *events.Cost {
	saved, _ := r.result(path)
	return saved.Cost
}
