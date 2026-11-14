package engine

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrNotParked means a run has no write waiting for a person to settle it.
var ErrNotParked = errors.New("the run is not parked on an unknown write")

// Answer takes one person's answer from the console or the API. The typed name is looked up in approvers.json for its
// roles and meets the same check as a channel's answer, but a console answer may approve a high-risk approval. A
// refusal is recorded on the run. The store's compare-and-set makes it single-use; the name is marked unverified. The
// answer that completes the approval resumes the run, and only that answer can.
func (e *Engine) Answer(approvalID string, answer store.Answer) (store.Approval, error) {
	who := approvers.Identity{Name: answer.By}
	if e.options.Approvers != nil {
		found, ok, err := e.options.Approvers.Person(answer.By)
		if err != nil {
			return store.Approval{}, fmt.Errorf("answering: %w", err)
		}
		if ok {
			who = found
		}
	}
	slot, err := e.judge(approvalID, who, answer.Slot, false)
	if err != nil {
		e.refuseHere(approvalID, answer, err)
		return store.Approval{}, err
	}
	given := answer
	given.Slot, given.Unverified = slot, true
	approval, err := e.take(approvalID, given)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		e.refuseHere(approvalID, answer, err)
	}
	return approval, err
}

// ViaConsole is the channel a refused answer from POST /api/approvals/{id} is recorded under when it names none.
const ViaConsole = "console"

// refuseHere records a refused console or API answer. A late answer is told by the stop it causes, and an answer to a
// run that has ended adds nothing after its last event.
func (e *Engine) refuseHere(approvalID string, answer store.Answer, why error) {
	approval, err := e.options.Store.Approval(approvalID)
	if err != nil || errors.Is(why, store.ErrApprovalExpired) {
		return
	}
	if run, _, err := e.options.Store.LoadRun(approval.RunID); err != nil || finalStatus(run.Status) {
		return
	}
	via := answer.Via
	if via == "" {
		via = ViaConsole
	}
	err = e.RefuseAnswer(approvalID, Refusal{Via: via, Reason: ReasonOf(why), User: answer.By})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		e.options.Logger.Error("a refused answer could not be recorded", slog.String("approvalId", approvalID),
			slog.Any("error", err))
	}
}

// The reasons of a refused answer, as approval.answer_refused names them.
const (
	ReasonUnmapped   = "unmapped"
	ReasonIneligible = "ineligible"
	ReasonStarter    = "starter"
	ReasonAnswered   = "answered"
	ReasonLate       = "late"
	ReasonReplaced   = "replaced"
	ReasonHighRisk   = "high-risk"
	ReasonChange     = "change-refused"
)

// ReasonOf names the refusal of an answer's error; anything it does not know reads as already answered, the refusal
// that changes nothing.
func ReasonOf(err error) string {
	for _, known := range []struct {
		err    error
		reason string
	}{
		{ErrHighRisk, ReasonHighRisk},
		{approvers.ErrIneligible, ReasonIneligible},
		{approvers.ErrStarter, ReasonStarter},
		{store.ErrApprovalExpired, ReasonLate},
		{store.ErrStaleRevision, ReasonReplaced},
		{store.ErrNotChangeable, ReasonChange},
		{store.ErrRaised, ReasonChange},
		{ErrRaise, ReasonChange},
		{store.ErrNoSuchSlot, ReasonIneligible},
	} {
		if errors.Is(err, known.err) {
			return known.reason
		}
	}
	return ReasonAnswered
}

// ErrHighRisk refuses an answer from a channel to an approval of a high-risk agent: that approval is answered on the
// console run page only, whatever a channel shows or sends.
var ErrHighRisk = errors.New("a high-risk approval is answered in the console only")

const riskHigh = "high"

// Verified is an answer whose person a channel's signed payload and the owner's mapping vouch for.
type Verified struct {
	Answer   store.Answer
	Identity approvers.Identity
}

// AnswerVerified takes an answer from a verified identity through the same path as Answer. Before the store is asked,
// a high-risk approval is refused, and the identity must hold an open slot by its name or a role and must not be the
// run's starter. The answer is recorded under the identity's name, verified.
func (e *Engine) AnswerVerified(approvalID string, verified Verified) (store.Approval, error) {
	slot, err := e.judge(approvalID, verified.Identity, "", true)
	if err != nil {
		return store.Approval{}, err
	}
	given := verified.Answer
	given.Slot, given.By, given.Unverified = slot, verified.Identity.Name, false
	return e.take(approvalID, given)
}

// judge is the one check every answer meets, whichever way it came. An approval no longer pending or past its deadline
// is left to the store to refuse. Otherwise the identity must hold an open slot by its name or a role and must not be
// the run's starter, and a channel may not answer a high-risk approval.
func (e *Engine) judge(approvalID string, who approvers.Identity, wanted string, channel bool) (string, error) {
	approval, err := e.options.Store.Approval(approvalID)
	if err != nil {
		return "", fmt.Errorf("answering: %w", err)
	}
	due := !approval.ExpiresAt.IsZero() && !e.options.Clock.Now().Before(approval.ExpiresAt)
	if approval.Status != store.ApprovalPending || due {
		return wanted, nil
	}
	defer e.lockRun(approval.RunID)()
	r, err := e.load(approval.RunID)
	if err != nil {
		return "", err
	}
	if channel && r.top.Risk == riskHigh {
		return "", ErrHighRisk
	}
	return approvers.Slot(approval, who, r.run.Actor, wanted)
}

// Refusal is an answer from a channel the guard refused: the connection, why, the channel's user id and the identity
// it maps to, when it maps.
type Refusal struct {
	Via      string
	Reason   string
	User     string
	Identity string
}

// RefuseAnswer writes approval.answer_refused on the approval's run. Nothing changes on the approval.
func (e *Engine) RefuseAnswer(approvalID string, refusal Refusal) error {
	approval, err := e.options.Store.Approval(approvalID)
	if err != nil {
		return fmt.Errorf("refusing an answer: %w", err)
	}
	return e.atApproval(approval, func(r *runner, a at, _ store.StepResult) {
		value := map[string]any{
			keyApproval: approval.ID, keyStep: ref(a), "via": refusal.Via, keyReason: refusal.Reason,
			"channelUser": refusal.User,
		}
		if refusal.Identity != "" {
			value["identity"] = refusal.Identity
		}
		r.custom(a, events.NameApprovalAnswerRefused, value)
	})
}

// atApproval runs do on the approval's step under its run's lock, then reports the run's failure.
func (e *Engine) atApproval(approval store.Approval, do func(*runner, at, store.StepResult)) error {
	defer e.lockRun(approval.RunID)()
	r, err := e.load(approval.RunID)
	if err != nil {
		return err
	}
	saved, found := r.result(approval.Path)
	if !found {
		return fmt.Errorf("run %s has no step at %s: %w", approval.RunID, approval.Path, store.ErrNotFound)
	}
	do(r, r.atPath(approval.Path, saved), saved)
	return r.failed()
}

func (e *Engine) take(approvalID string, given store.Answer) (store.Approval, error) {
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
	return e.atApproval(approval, func(r *runner, a at, saved store.StepResult) {
		r.custom(a, events.NameApprovalAnswered, answeredValue(approval))
		if len(approval.Reopened) > 0 {
			r.tellChannels(a, r.outboxOnly(a.step.Via), "A value changed, approve again: "+approvalText(a))
			r.tellCards(a, NoteReopened, approval)
		} else {
			r.tellCards(a, NoteAnswered, approval)
		}
		if approval.Status != store.ApprovalPending {
			saved.Answered = &approval
			r.save(approval.Path, saved)
		}
	})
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

// cardsShown is where the cards of one note belong: the run, the approval step and its trace.
type cardsShown struct {
	runID      string
	step       *events.StepRef
	trace      *events.Trace
	approvalID string
}

// recordCards writes notify.sent for each card a channel reports, under the run's lock. A report that comes after the
// run ended is left to the card's own record, so RUN_FINISHED stays the last event of the stream.
func (e *Engine) recordCards(shown cardsShown, sent []CardSent) {
	if len(sent) == 0 {
		return
	}
	defer e.lockRun(shown.runID)()
	if run, _, err := e.options.Store.LoadRun(shown.runID); err == nil && finalStatus(run.Status) {
		return
	}
	for _, card := range sent {
		value := map[string]any{
			keyStep: shown.step, "channel": card.Connection, "to": card.To, keyApproval: shown.approvalID,
			"card": card.Card,
		}
		if card.Thread != "" {
			value["thread"] = card.Thread
		}
		if card.Reason != "" {
			value[keyReason] = card.Reason
		}
		stamped := events.Custom(events.NameNotifySent, value)
		stamped.RunID = shown.runID
		stamped.Timestamp = events.Stamp{Time: e.options.Clock.Now()}
		stamped.Trace = shown.trace
		if _, err := e.options.Store.AppendEvent(shown.runID, stamped); err != nil {
			e.options.Logger.Error("a card could not be recorded", slog.String("runId", shown.runID),
				slog.Any("error", err))
			return
		}
		e.options.Hub.Notify(shown.runID)
	}
}
