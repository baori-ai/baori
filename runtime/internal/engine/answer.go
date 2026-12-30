package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/engine/cards"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/replay"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrNotParked means a run has no write waiting for a person to settle it.
var ErrNotParked = errors.New("the run is not parked on an unknown write")

// Answer takes one person's answer from the console or the API. The typed name is looked up in approvers.json for its
// roles and meets the same check as a channel's answer; a high-risk approval takes it on fakes only, as live mode
// needs a fresh sign-in. A refusal is recorded on the run. The store's compare-and-set makes it single-use; the name
// is marked unverified. The answer that completes the approval resumes the run, and only that answer can.
func (e *Engine) Answer(approvalID string, answer store.Answer) (store.Approval, error) {
	who, err := answering.Who(e.options.Approvers, answer.By)
	if err != nil {
		return store.Approval{}, fmt.Errorf("answering: %w", err)
	}
	high := answering.Risky{Through: answering.ByKey, Live: e.options.Mode == ModeLive}
	slot, err := e.judge(approvalID, who, answer.Slot, high)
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
	err = e.RefuseAnswer(approvalID, Refusal{Via: answering.Via(answer), Reason: ReasonOf(why), User: answer.By})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		e.options.Logger.Error("a refused answer could not be recorded", slog.String("approvalId", approvalID),
			slog.Any("error", err))
	}
}

// ReasonOf names the refusal of an answer's error as answering.ReasonOf does, a refused raise included.
func ReasonOf(err error) string {
	return answering.ReasonOf(err, answering.Known{Err: ErrRaise, Reason: answering.Change})
}

// ErrHighRisk refuses an answer from a channel to an approval of a high-risk agent, as answering.ErrHighRisk.
var ErrHighRisk = answering.ErrHighRisk

// ErrReconfirm refuses a high-risk answer in live mode with no fresh sign-in, as answering.ErrReconfirm.
var ErrReconfirm = answering.ErrReconfirm

const riskHigh = "high"

// Verified is an answer whose person a channel vouches for, as answering.Verified.
type Verified = answering.Verified

// AnswerVerified takes an answer from a verified identity through the same path as Answer. Before the store is asked,
// a high-risk approval is refused from a channel and taken from a console sign-in only within its window, and the
// identity must hold an open slot by its name or a role and must not be the run's starter. The answer is recorded
// under the identity's name, verified, with the signed-in person and the sign-in time it used, never a token.
func (e *Engine) AnswerVerified(approvalID string, verified Verified) (store.Approval, error) {
	high := answering.Risky{Through: answering.ByChannel, SignedIn: verified.SignedIn, Window: verified.Window}
	if verified.SignedIn != nil {
		high.Through = answering.BySignIn
	}
	slot, err := e.judge(approvalID, verified.Identity, "", high)
	if err != nil {
		return store.Approval{}, err
	}
	given := verified.Answer
	given.Slot, given.By, given.Unverified = slot, verified.Identity.Name, false
	if verified.SignedIn != nil {
		given.Person, given.SignedInAt = verified.SignedIn.Name(), verified.SignedIn.AuthTime
	}
	return e.take(approvalID, given)
}

// judge is the one check every answer meets, whichever way it came. An approval no longer pending or past its deadline
// is left to the store to refuse. Otherwise the identity must hold an open slot by its name or a role and must not be
// the run's starter, and a high-risk approval takes only the answers its check allows.
func (e *Engine) judge(approvalID string, who approvers.Identity, wanted string, high answering.Risky) (string, error) {
	approval, err := e.options.Store.Approval(approvalID)
	if err != nil {
		return "", fmt.Errorf("answering: %w", err)
	}
	if approval.Status != store.ApprovalPending || answering.Due(approval, e.options.Clock.Now()) {
		return wanted, nil
	}
	r, err := e.load(approval.RunID)
	if err != nil {
		return "", err
	}
	if r.top.Risk == riskHigh {
		if err := high.Check(e.options.Clock.Now()); err != nil {
			return "", err
		}
	}
	return approvers.Slot(approval, who, r.run.Actor, wanted)
}

// Refusal is an answer from a channel the guard refused, as answering.Refusal.
type Refusal = answering.Refusal

// RefuseAnswer writes approval.answer_refused on the approval's run. Nothing changes on the approval.
func (e *Engine) RefuseAnswer(approvalID string, refusal Refusal) error {
	approval, err := e.options.Store.Approval(approvalID)
	if err != nil {
		return fmt.Errorf("refusing an answer: %w", err)
	}
	return e.atApproval(approval, func(r *runner, a at, _ store.StepResult) {
		r.custom(a, events.NameApprovalAnswerRefused, refusal.Value(approval.ID, ref(a)))
	}, func(error) {})
}

// atApproval runs do on the approval's step under its run's lock, then calls then with the run's failure, and reports
// it. While a drive holds the lock, as when a sibling step runs long, both run once the drive lets it go and atApproval
// answers at once.
func (e *Engine) atApproval(approval store.Approval, do func(*runner, at, store.StepResult), then func(error)) error {
	var failed error
	now := e.runs.After(approval.RunID, func(later bool) {
		failed = e.atApprovalLocked(approval, do)
		then(failed)
		if later {
			e.failedLater(approval.RunID, "an answer could not be recorded on its run", failed)
		}
	})
	if !now {
		return nil
	}
	return failed
}

func (e *Engine) atApprovalLocked(approval store.Approval, do func(*runner, at, store.StepResult)) error {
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
	if err := e.control.Answer(); err != nil {
		return store.Approval{}, err
	}
	if err := e.keepsDisclosure(approvalID, given); err != nil {
		return store.Approval{}, err
	}
	given.At = e.options.Clock.Now()
	approval, err := e.options.Store.AnswerApproval(approvalID, given)
	if errors.Is(err, store.ErrApprovalExpired) {
		return store.Approval{}, e.settler().RefuseLate(approvalID, given.At, err)
	}
	if err != nil {
		return store.Approval{}, fmt.Errorf("answering: %w", err)
	}
	if err := e.recordAnswer(approval); err != nil {
		return approval, err
	}
	return approval, nil
}

// keepsDisclosure refuses a change that takes the AI disclosure out of the message it changes.
func (e *Engine) keepsDisclosure(approvalID string, given store.Answer) error {
	if len(given.Change) == 0 {
		return nil
	}
	approval, err := e.options.Store.Approval(approvalID)
	if err != nil {
		return fmt.Errorf("answering: %w", err)
	}
	r, err := e.load(approval.RunID)
	if err != nil {
		return err
	}
	return e.teller().Dropped(r.top, approval, given.Change)
}

// recordAnswer records the answer on its run and resumes the run when the answer completed the approval.
func (e *Engine) recordAnswer(approval store.Approval) error {
	resume := func(failed error) {
		if failed == nil && approval.Status != store.ApprovalPending && !e.control.Keeps() {
			e.resume(approval.RunID)
		}
	}
	return e.atApproval(approval, func(r *runner, a at, saved store.StepResult) {
		r.custom(a, events.NameApprovalAnswered, answering.Value(approval))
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
	}, resume)
}

// ParkedWrite is what a person needs to know to settle an unknown write.
type ParkedWrite struct {
	RunID       string   `json:"runId"`
	Step        string   `json:"step"`
	Tool        string   `json:"tool"`
	OperationID string   `json:"operationId"`
	Key         []string `json:"key,omitempty"`
	Unknown     string   `json:"unknown"`
	Needs       []string `json:"needs,omitempty"`
}

// Parked lists the unknown writes of every parked run.
func (e *Engine) Parked() ([]ParkedWrite, error) {
	runs, err := e.options.Store.Runs(store.RunParked)
	if err != nil {
		return nil, fmt.Errorf("listing parked runs: %w", err)
	}
	parked := []ParkedWrite{}
	for _, run := range runs {
		ops, err := replay.Unsettled(e.options.Store, run.ID)
		if err != nil {
			return nil, err
		}
		for _, op := range ops {
			parked = append(parked, ParkedWrite{
				RunID: run.ID, Step: op.Path, Tool: op.Tool, OperationID: op.ID, Key: op.Key,
				Unknown: replay.Unknown(op),
				Needs:   e.needsOf(run.ID, op.Path),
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
	Output      map[string]any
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
	defer e.runs.Lock(runID)()
	r, err := e.load(runID)
	if err != nil {
		return store.Operation{}, err
	}
	if r.run.Status != store.RunParked {
		return store.Operation{}, fmt.Errorf("run %s: %w", runID, ErrNotParked)
	}
	ops, err := replay.Unsettled(e.options.Store, runID)
	if err != nil {
		return store.Operation{}, err
	}
	at := slices.IndexFunc(ops, func(op store.Operation) bool { return op.ID == settlement.OperationID })
	if at < 0 {
		return store.Operation{}, fmt.Errorf("run %s has no unknown write %q: %w",
			runID, settlement.OperationID, ErrNotParked)
	}
	op, outcome := ops[at], answering.Outcome(settlement.Happened)
	output, err := answering.Saved(r.stepOutput(op.Path), settlement.Happened, settlement.By, settlement.Output)
	if err == nil {
		err = e.settleStored(op, settlement.Happened, output)
	}
	if err != nil {
		return store.Operation{}, fmt.Errorf("settling the write of run %s: %w", runID, err)
	}
	r.finishSettled(op, outcome, settlement, output)
	return op, r.failed()
}

// settleStored records a person's word, with what they say the write answered in the same update. A write already saved
// done stays done when they say it did not happen, so it can never be sent again.
func (e *Engine) settleStored(op store.Operation, happened bool, output any) error {
	outcome := store.Outcome{Status: answering.Outcome(happened)}
	if happened {
		outcome = replay.Outcome(context.Background(), store.StepResult{Output: output})
	}
	if op.Status == store.OpDone && !happened {
		return nil
	}
	return e.options.Store.UpdateOperation(op.ID, outcome)
}

func (r *runner) finishSettled(op store.Operation, outcome string, settlement Settlement, output any) {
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
	res.Output = output
	if !settlement.Happened {
		res.Status = events.StatusFailed
		res.Output = nil
		res.Error = "the write did not happen, " + settlement.By + " said so"
		res.NoFallback = true
	}
	r.complete(a, res)
	r.setStatus(store.RunRunning)
}

// stepOutput is the output schema of the step at a path of the run.
func (r *runner) stepOutput(path string) json.RawMessage {
	saved, _ := r.result(path)
	return grant.OutputSchema(r.e.options.Tools, r.atPath(path, saved).step)
}

// tellCards tells the approval channels of a note, with the approval as the store holds it now. They show it away
// from the run's lock, and cards.Recorder writes notify.sent for each card they report while the approval is pending.
func (r *runner) tellCards(a at, kind string, given store.Approval) {
	if r.e.options.Channels == nil {
		return
	}
	approval := given
	if current, err := r.e.options.Store.Approval(given.ID); err == nil {
		approval = current
	}
	note := ChannelNote{
		Kind: kind, Approval: approval, Agent: r.top.Agent, Title: approvalText(a), Risk: r.top.Risk, Via: a.step.Via,
	}
	shown := cards.Shown{
		RunID: r.run.ID, Step: ref(a), Trace: r.stepTrace(a), ApprovalID: approval.ID,
		Settled: approval.Status != store.ApprovalPending,
	}
	r.e.options.Channels.Send(note, func(sent []CardSent) { r.e.cardRecorder().Record(shown, sent) })
}

// cardRecorder is the engine as a channel's reports of the cards it showed reach it.
func (e *Engine) cardRecorder() cards.Recorder {
	o := e.options
	return cards.Recorder{Store: o.Store, Lock: e.runs.Lock, Now: o.Clock.Now, Logger: o.Logger, Hub: o.Hub}
}

// deadlines is the engine as waitFor deadlines and late events reach it.
func (e *Engine) deadlines() waitdue.Deadlines[acting] {
	return waitdue.Deadlines[acting]{
		Store: e.options.Store, Scheduler: cmp.Or(e.options.WaitDeadlines, e.options.Wakes), Clock: e.options.Clock,
		Logger: e.options.Logger, Spawn: e.spawn, Failed: e.failedLater, Lock: e.runs.Lock, After: e.runs.After,
		Resume: e.resume, Deliver: e.deliverLocked, Open: e.open,
	}
}

// Arms is what arms, claims and starts the run's branches.
func (a acting) Arms() branchrun.Arms {
	o := a.r.e.options
	return branchrun.Arms{
		Store: o.Store, Wakes: o.Wakes, Invoker: o.BranchWakes, Clock: o.Clock, IDs: o.IDs, Logger: o.Logger,
	}
}
