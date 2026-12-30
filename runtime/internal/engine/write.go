package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/replay"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// writer carries one write step through its attempts. The operation id is minted once, or taken from the approval that
// bound it, so every attempt of this intent reuses it.
type writer struct {
	r         *runner
	a         at
	operation string
	digest    string
	sent      string
	key       []string
	firstSent time.Time
	unknown   bool
	// kept is the operation a write that runs again found already done.
	kept *store.Operation
	// prior is the operation a write that runs again found sent with no answer.
	prior *store.Operation
}

func (r *runner) runWrite(ctx context.Context, a at) store.StepResult {
	w := &writer{r: r, a: a, operation: r.operationOf(a)}
	w.prior = w.sentBefore()
	for attempt := a.firstTry(); ; attempt++ {
		if res, refused := w.authorise(ctx, attempt); refused {
			return res
		}
		if res, ended := w.again(ctx, attempt); ended {
			return res
		}
		answer, err := w.send(ctx, attempt)
		if err == nil {
			return w.done(ctx, attempt, answer)
		}
		if res, again := w.afterError(ctx, attempt, err); !again {
			return res
		}
	}
}

// operationFor gives the id an approval already bound for a write path, or else the action id of the run and the path,
// so a run that comes back after a crash meets its own operation and never sends it twice.
func (r *runner) operationFor(path string) string {
	for _, approval := range r.approvalsOf(path) {
		return approval.Binding.OperationID
	}
	return loop.ActionID(r.run.ID, path)
}

// sentBefore finds the operation of this write that an earlier drive of the run sent and got no answer for, read
// before this attempt records itself over it. Inside a loop it is the item's own action id. Elsewhere it is the one
// unresolved operation at the write's path, which an older guard may have given another id: the write takes that id
// over, so a run resumed after a crash sends again only under it, inside the provider's retention, or parks for a
// person: never under a new id (P3-05).
func (w *writer) sentBefore() *store.Operation {
	found, err := w.r.e.options.Store.Unresolved(w.r.run.ID)
	if err != nil {
		return nil
	}
	inside := loop.Inside(w.a.path)
	for _, op := range found {
		if op.ID == w.operation || (!inside && op.Path == w.a.path) {
			w.operation = op.ID
			return &op
		}
	}
	return nil
}

// again carries a write that runs again after a crash: a done operation gives its kept answer and sends nothing, a done
// one that kept none waits for a person, and one sent with no answer goes through the unknown-write rules.
func (w *writer) again(ctx context.Context, attempt int) (store.StepResult, bool) {
	if w.kept != nil {
		if res, answered := replay.Result(ctx, *w.kept); answered {
			return w.under(res), true
		}
		return w.resolve(ctx, w.kept.Attempt), true
	}
	if w.prior == nil {
		return store.StepResult{}, false
	}
	w.unknown, w.firstSent, w.sent = true, w.prior.Created, w.digest
	w.prior = nil
	w.update(store.OpUnknown)
	if w.sameIDRetryAllowed(ctx, attempt) {
		return store.StepResult{}, false
	}
	return w.resolve(ctx, attempt), true
}

// approvalsOf gives the approvals with an operation id for a write path. A skip's record has none: the id is minted at
// the send, so a skip disturbs no id of the stream.
func (r *runner) approvalsOf(path string) []store.StepResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	return approved.Binding(r.saved, path)
}

// authorise does everything that must hold before a request may leave: the input is the approved one, no sibling has
// ended the group, the operation is on record and the unique key is held. It ends the step when one does not hold.
func (w *writer) authorise(ctx context.Context, attempt int) (store.StepResult, bool) {
	if attempt > w.a.firstTry() {
		if res, ended := w.remap(ctx, attempt); ended {
			return res, true
		}
	}
	if err := checkAgainst(w.a.step.Input, w.a.input); err != nil {
		sentence := fmt.Sprintf("the mapped input of %s does not fit its tool: %s", w.a.path, err)
		return w.refuse(ctx, events.NameGuardBlocked, sentence, attempt), true
	}
	digest, err := bind.Digest(w.a.input)
	if err != nil {
		return w.refuse(ctx, events.NameGuardBlocked, err.Error(), attempt), true
	}
	w.digest = digest
	if err := w.checkApprovals(); err != nil {
		return w.refuse(ctx, events.NameApprovalRefused, err.Error(), attempt), true
	}
	if sibling := w.a.frame.fence.RaisedBy(); sibling != "" && !w.unknown {
		sentence := fmt.Errorf("step %s did not start, its sibling %s had ended the group", w.a.path, sibling)
		res := failureOf(sentence, attempt)
		res.CutOff = true
		return res, true
	}
	if sentence := w.record(attempt); sentence != "" {
		return w.refuse(ctx, events.NameGuardBlocked, sentence, attempt), true
	}
	return store.StepResult{}, false
}

// checkApprovals is the execute-time check. A write is held to the approvals that bind it, and a fallback also to those
// of every write it falls back from, for the fields that write has (D-01M6JQ19F2MB7MHMPYA86068XM), and after a skip to
// the line that cleared it. Only a write's own fallback lies under its path, and a group has no approvals, so going up
// the path finds exactly those. A write that names an approval must also be bound by it.
func (w *writer) checkApprovals() error {
	if err := w.boundByTheNamedApproval(); err != nil {
		return err
	}
	if err := w.heldToTheLinesAround(); err != nil {
		return err
	}
	if err := w.heldTo(w.a.path, bind.Check); err != nil {
		return err
	}
	for origin := parentPath(w.a.path); origin != ""; origin = parentPath(origin) {
		if err := w.heldTo(origin, bind.CheckCarried); err != nil {
			return err
		}
		if err := w.refusedAfterASkip(origin); err != nil {
			return err
		}
	}
	return nil
}

// boundByTheNamedApproval holds a write to the approval it names: one by that id must bind the write or a write it
// falls back from. Whether that approval has been answered is for heldTo to say.
func (w *writer) boundByTheNamedApproval() error {
	named := w.a.step.Approval
	if named == "" || planpath.NamesItsApproval(w.r.top, w.a.path, named) {
		return nil
	}
	return fmt.Errorf("step %s names the approval %s, and no approval by that id binds it", w.a.path, named)
}

// heldTo walks the plan rather than the saved results, so an approval that failed or never ran still counts: each one
// that binds the write path must have a finished answer or a recorded skip, and the input must be what that holds.
func (w *writer) heldTo(writePath string, check func(map[string]any, any) error) error {
	return approved.HeldTo(w.r.approvalsBinding(writePath), w.r.result, w.a.input, check)
}

func (w *writer) remap(ctx context.Context, attempt int) (store.StepResult, bool) {
	res, ok := w.r.mapInput(ctx, &w.a)
	if ok {
		return store.StepResult{}, false
	}
	if w.unknown {
		return w.resolve(ctx, attempt), true
	}
	return res, true
}

func (w *writer) record(attempt int) string {
	key, sentence, err := w.uniqueKey()
	if err != nil {
		return err.Error()
	}
	w.key = key
	options := w.r.e.options
	err = options.Store.CreateOperation(store.Operation{
		ID: w.operation, RunID: w.r.run.ID, Path: w.a.path, Attempt: attempt, Tool: w.a.step.Tool,
		Digest: w.digest, Status: stepplan.OpStatus(w.unknown || w.prior != nil), Key: key, Created: options.Clock.Now(),
	})
	var settled *store.SettledOperation
	if errors.As(err, &settled) && w.a.expired == nil {
		w.kept = &settled.Operation
		return ""
	}
	if err != nil && !w.settledAgain(err) {
		return fmt.Sprintf("the write is refused: %s", err)
	}
	if len(key) == 0 {
		return ""
	}
	won, err := options.Store.ClaimUnique(w.a.step.Tool, key, w.operation)
	if err != nil {
		return fmt.Sprintf("the write is refused, its unique key could not be claimed: %s", err)
	}
	if !won {
		return sentence
	}
	return ""
}

func (w *writer) uniqueKey() (key []string, sentence string, err error) {
	return stepplan.UniqueKey(w.a.step, w.a.path, w.a.frame.scope.Lookup, w.r.e.options.Mode == ModeFakes)
}

// refuse says why an attempt may not leave. After an attempt with no answer the refusal settles nothing, so the run
// parks for a person; the retry's own record may have moved the operation on, so it is put back as unknown first.
func (w *writer) refuse(ctx context.Context, name, sentence string, attempt int) store.StepResult {
	w.r.custom(w.a, name, map[string]any{keyStep: ref(w.a), keyOperation: w.operation, keyReason: sentence})
	if w.unknown {
		w.update(store.OpUnknown)
		return w.resolve(ctx, attempt)
	}
	return store.StepResult{Status: store.StepRefused, Attempt: attempt, Error: sentence, NoFallback: true}
}

// send marks the operation sent and emits write.sent, both before the request leaves.
func (w *writer) send(ctx context.Context, attempt int) (wire.ExecuteResponse, error) {
	call := stepplan.ToolCallID(w.a.path, attempt)
	w.r.emitToolCall(w.a, call)
	w.update(store.OpSent)
	w.sent = w.digest
	if w.firstSent.IsZero() {
		w.firstSent = w.r.e.options.Clock.Now()
	}
	w.r.custom(w.a, events.NameWriteSent, map[string]any{
		keyStep: ref(w.a), keyOperation: w.operation, keyDigest: w.digest, keyOutcome: store.OpSent, keyAttempt: attempt,
	})
	bounded, cancel := stepplan.WithTimeout(ctx, w.a.step)
	defer cancel()
	answer, err := w.r.execute(bounded, w.a, try{attempt: attempt, operation: w.operation})
	if err == nil {
		w.r.emitToolResult(w.a, call, answer.Output)
	}
	return answer, err
}

func (w *writer) update(status string) {
	w.move(store.Outcome{Status: status})
}

// move records the operation's outcome in one durable update.
func (w *writer) move(outcome store.Outcome) {
	err := w.r.e.options.Store.UpdateOperation(w.operation, outcome)
	if err != nil && !w.settledAgain(err) {
		w.r.fail(fmt.Errorf("recording operation %s as %s: %w", w.operation, outcome.Status, err))
	}
}

func (w *writer) done(ctx context.Context, attempt int, answer wire.ExecuteResponse) store.StepResult {
	res := stepplan.DoneWith(answer.Output, answer)
	res.Attempt = attempt
	w.move(replay.Outcome(ctx, res))
	w.reconciled(store.OpDone, "retry", attempt)
	return w.under(res)
}

// under puts a slow write's operation id on its result, so a retry after its ticket deadline goes under it again.
func (w *writer) under(res store.StepResult) store.StepResult {
	if w.a.step.Slow {
		res.Operation = w.operation
	}
	return res
}

func (w *writer) reconciled(outcome, by string, attempt int) {
	if !w.unknown {
		return
	}
	w.unknown = false
	w.r.custom(w.a, events.NameWriteReconciled, map[string]any{
		keyStep: ref(w.a), keyOperation: w.operation, keyDigest: w.digest,
		keyOutcome: outcome, "resolvedBy": by, keyAttempt: attempt,
	})
}

// afterError sorts a failed attempt. No answer means the write may have reached the provider, so it is never a failure
// and only a same-id retry or a person can resolve it. An answer that says it failed may be retried under the same id.
func (w *writer) afterError(ctx context.Context, attempt int, err error) (store.StepResult, bool) {
	err = stepplan.StatedInLive(w.r.e.options.Mode == ModeLive, err)
	if errors.Is(err, wire.ErrNoAnswer) {
		w.unknown = true
		w.update(store.OpUnknown)
		if w.sameIDRetryAllowed(ctx, attempt) && w.r.backoff(ctx, w.a.step, attempt) == nil {
			return store.StepResult{}, true
		}
		return w.resolve(ctx, attempt), false
	}
	w.update(store.OpFailed)
	w.reconciled(store.OpFailed, "retry", attempt)
	if attempt >= stepplan.Tries(w.a.step) || !wire.Retryable(err) {
		return failureOf(err, attempt), false
	}
	if waited := w.r.backoff(ctx, w.a.step, attempt); waited != nil {
		return interrupted(err, waited, attempt), false
	}
	return store.StepResult{}, true
}

func (w *writer) sameIDRetryAllowed(ctx context.Context, attempt int) bool {
	age := w.r.e.options.Clock.Now().Sub(w.firstSent)
	return ctx.Err() == nil && stepplan.SameIDRetry(w.a.step, age, attempt)
}

// resolve ends a write no same-id retry can settle: the tool's own reconcile says it is done, or a person has to. It is
// asked once, within the step's timeout, and anything but done with an answer parks the run.
func (w *writer) resolve(ctx context.Context, attempt int) store.StepResult {
	answer, found := w.reconcile(ctx)
	switch {
	case found:
		w.unknown = true
		res := stepplan.DoneWith(answer.Output, wire.ExecuteResponse{})
		res.Attempt = attempt
		w.move(replay.Outcome(ctx, res))
		w.reconciled(store.OpDone, "reconcile", attempt)
		return w.under(res)
	case w.kept != nil:
		return w.parkUnanswered()
	default:
		return w.park(attempt)
	}
}

// reconcile asks the worker what happened to the operation when the step declares it. A live connector tool's call does
// not pass the worker, so nothing there can answer.
func (w *writer) reconcile(ctx context.Context) (wire.ReconcileResponse, bool) {
	r := w.r
	if !w.a.step.Reconcile || r.e.options.Mode == ModeLive && grant.IsConnector(w.a.step) {
		return wire.ReconcileResponse{}, false
	}
	bounded, cancel := stepplan.WithTimeout(ctx, w.a.step)
	defer cancel()
	answer, err := r.worker().Reconcile(bounded, wire.ReconcileRequest{
		Agent: r.top.Agent, Path: plan.StepPathOf(w.a.path), OperationID: w.operation,
	})
	return answer, err == nil && answer.Outcome == store.OpDone
}

func (w *writer) park(attempt int) store.StepResult {
	w.r.custom(w.a, events.NameRunParked, map[string]any{
		keyStep: ref(w.a), keyOperation: w.operation, keyDigest: w.sent, keyReason: events.ParkUnknownWrite,
		keySentence: parkedSentence(w.a.step),
	})
	return store.StepResult{
		Status: events.StatusParked, Attempt: attempt, NoFallback: true,
		Error: "the write was sent and no answer came back, a person must say whether it happened",
	}
}

// parkUnanswered parks a write that is done and kept no answer. It is never sent again: a person says what it answered.
func (w *writer) parkUnanswered() store.StepResult {
	w.r.custom(w.a, events.NameRunParked, map[string]any{
		keyStep: ref(w.a), keyOperation: w.operation, keyDigest: w.digest, keyReason: events.ParkUnknownWrite,
		keySentence: "the guard does not know " + replay.Unknown(*w.kept),
	})
	return store.StepResult{
		Status: events.StatusParked, Attempt: w.kept.Attempt, NoFallback: true,
		Error: "the write was done and its answer was not kept, a person must say what it answered",
	}
}

func parkedSentence(s *plan.Step) string {
	return "the guard does not know whether " + s.Tool + " took effect"
}
