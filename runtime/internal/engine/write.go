package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// unknownRetries is how many attempts a write gets at least when the provider supports a same-id retry.
const unknownRetries = 2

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
	// kept is the operation an item that ran again inside a loop found already done, with its answer (B6).
	kept *store.Operation
	// prior is the operation an item that ran again inside a loop found sent with no answer (B6).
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
			return w.done(attempt, answer)
		}
		if res, again := w.afterError(ctx, attempt, err); !again {
			return res
		}
	}
}

// operationFor gives the id an approval already bound for a write path, or a new one.
func (r *runner) operationFor(path string) string {
	for _, approval := range r.approvalsOf(path) {
		return approval.Binding.OperationID
	}
	if loop.Inside(path) {
		return loop.ActionID(r.run.ID, path)
	}
	return "op_" + r.e.options.IDs.Hex(stepplan.IDSize)
}

// sentBefore finds the operation of a write inside a loop that an earlier run of its item sent and got no answer for,
// read before this attempt records itself over it.
func (w *writer) sentBefore() *store.Operation {
	if !loop.Inside(w.a.path) {
		return nil
	}
	found, err := w.r.e.options.Store.Unresolved(w.r.run.ID)
	if err != nil {
		return nil
	}
	for _, op := range found {
		if op.ID == w.operation {
			return &op
		}
	}
	return nil
}

// again carries a write inside a loop whose item runs again after a crash: a settled operation gives its kept answer
// and sends nothing, and one sent with no answer goes through the unknown-write rules, a same-id retry or a person.
func (w *writer) again(ctx context.Context, attempt int) (store.StepResult, bool) {
	if w.kept != nil {
		var output any
		_ = json.Unmarshal(w.kept.Answer, &output)
		res := doneWith(output, wire.ExecuteResponse{})
		res.Attempt = attempt
		return res, true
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
	return w.park(attempt), true
}

// approvalsOf gives the approvals with an operation id for a write path. A skip's record has none: the id is minted at
// the send, so a skip disturbs no id of the stream.
func (r *runner) approvalsOf(path string) []store.StepResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	found := []store.StepResult{}
	for _, name := range slices.Sorted(maps.Keys(r.saved)) {
		res := r.saved[name]
		if res.Binding != nil && !res.Binding.Skipped && res.Binding.Path == path {
			found = append(found, res)
		}
	}
	return found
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
		return w.refuse(events.NameGuardBlocked, sentence, attempt), true
	}
	digest, err := bind.Digest(w.a.input)
	if err != nil {
		return w.refuse(events.NameGuardBlocked, err.Error(), attempt), true
	}
	w.digest = digest
	if err := w.checkApprovals(); err != nil {
		return w.refuse(events.NameApprovalRefused, err.Error(), attempt), true
	}
	if sibling := w.a.frame.fence.RaisedBy(); sibling != "" && !w.unknown {
		sentence := fmt.Errorf("step %s did not start, its sibling %s had ended the group", w.a.path, sibling)
		res := failureOf(sentence, attempt)
		res.CutOff = true
		return res, true
	}
	if sentence := w.record(attempt); sentence != "" {
		return w.refuse(events.NameGuardBlocked, sentence, attempt), true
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
	for origin := planpath.Parent(w.a.path); origin != ""; origin = planpath.Parent(origin) {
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
	if named == "" {
		return nil
	}
	isNamed := func(path string) bool { return planpath.StepAt(w.r.top, path).ID == named }
	for origin := w.a.path; origin != ""; origin = planpath.Parent(origin) {
		if slices.ContainsFunc(planpath.Approvals(w.r.top, origin), isNamed) {
			return nil
		}
	}
	return fmt.Errorf("step %s names the approval %s, and no approval by that id binds it", w.a.path, named)
}

// heldTo walks the plan rather than the saved results, so an approval that failed or never ran still counts: each one
// that binds the write path must have a finished answer or a recorded skip, and the input must be what that holds.
func (w *writer) heldTo(writePath string, check func(map[string]any, any) error) error {
	for _, path := range planpath.Approvals(w.r.top, writePath) {
		approval, _ := w.r.result(path)
		if approval.Binding == nil || (approval.Status != events.StatusDone && !approval.Binding.Skipped) {
			return fmt.Errorf("the approval at %s has not finished with an answer", path)
		}
		if err := check(approval.Binding.Input, w.a.input); err != nil {
			return fmt.Errorf("the approval at %s: %w", path, err)
		}
	}
	return nil
}

func (w *writer) remap(ctx context.Context, attempt int) (store.StepResult, bool) {
	res, ok := w.r.mapInput(ctx, &w.a)
	if ok {
		return store.StepResult{}, false
	}
	if w.unknown {
		return w.park(attempt), true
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
		Digest: w.digest, Status: store.OpPending, Key: key, Created: options.Clock.Now(),
	})
	var settled *store.SettledOperation
	if errors.As(err, &settled) && loop.Inside(w.a.path) {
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
	s := w.a.step
	names := make([]string, 0, len(s.Unique))
	fields := make([]string, 0, len(s.Unique))
	for _, path := range s.Unique {
		value, found := w.a.frame.scope.Lookup(path)
		if !found {
			return nil, "", fmt.Errorf("step %s needs %s for its unique rule, and the context has none", w.a.path, path)
		}
		key = append(key, path+"="+fmt.Sprint(value))
		names = append(names, uniqueName(path)+" "+fmt.Sprint(value))
		fields = append(fields, uniqueName(path))
	}
	said := "already done once for " + strings.Join(names, " and ")
	if w.r.e.options.Mode != ModeFakes {
		return key, said, nil
	}
	teach := "the unique rule on %s allows one for each %s, and the store keeps it across a restart, " +
		"so removing storage/baori.db resets it on fakes"
	return key, said + ": " + fmt.Sprintf(teach, s.Tool, strings.Join(fields, " and ")), nil
}

func uniqueName(path string) string {
	parts := strings.Split(path, ".")
	if parts[0] == "input" {
		return parts[len(parts)-1]
	}
	return parts[0]
}

// refuse says why an attempt may not leave. After an attempt with no answer the refusal settles nothing, so the run
// parks for a person; the retry's own record may have moved the operation on, so it is put back as unknown first.
func (w *writer) refuse(name, sentence string, attempt int) store.StepResult {
	w.r.custom(w.a, name, map[string]any{keyStep: ref(w.a), keyOperation: w.operation, keyReason: sentence})
	if w.unknown {
		w.update(store.OpUnknown)
		return w.park(attempt)
	}
	return store.StepResult{Status: store.StepRefused, Attempt: attempt, Error: sentence, NoFallback: true}
}

// send marks the operation sent and emits write.sent, both before the request leaves.
func (w *writer) send(ctx context.Context, attempt int) (wire.ExecuteResponse, error) {
	call := toolCallID(w.a, attempt)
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
	err := w.r.e.options.Store.UpdateOperation(w.operation, store.Outcome{Status: status})
	if err != nil && !w.settledAgain(err) {
		w.r.fail(fmt.Errorf("recording operation %s as %s: %w", w.operation, status, err))
	}
}

func (w *writer) done(attempt int, answer wire.ExecuteResponse) store.StepResult {
	w.settle(answer.Output)
	w.reconciled(store.OpDone, attempt)
	res := doneWith(answer.Output, answer)
	res.Attempt = attempt
	if w.a.step.Slow {
		res.Operation = w.operation
	}
	return res
}

// settle records the operation done; inside a loop it keeps the answer, so an item that runs again gives it (B6).
func (w *writer) settle(output any) {
	if !loop.Inside(w.a.path) {
		w.update(store.OpDone)
		return
	}
	answer, _ := json.Marshal(output)
	err := w.r.e.options.Store.UpdateOperation(w.operation, store.Outcome{Status: store.OpDone, Answer: answer})
	if err != nil && !w.settledAgain(err) {
		w.r.fail(fmt.Errorf("recording operation %s as %s: %w", w.operation, store.OpDone, err))
	}
}

func (w *writer) reconciled(outcome string, attempt int) {
	if !w.unknown {
		return
	}
	w.unknown = false
	w.r.custom(w.a, events.NameWriteReconciled, map[string]any{
		keyStep: ref(w.a), keyOperation: w.operation, keyDigest: w.digest,
		keyOutcome: outcome, "resolvedBy": "retry", keyAttempt: attempt,
	})
}

// statedInLive reads a write's stated failure as no usable answer in live mode. On fakes a denial proves only that the
// denied call sent nothing (FR-25); where real money moves the worker's word that a write failed is not trusted to mean
// nothing happened, so it opens no fallback (D-01M6ZG8MD50Q3PWAVC1TGY0092).
func (w *writer) statedInLive(err error) error {
	var stated *wire.CallError
	if w.r.e.options.Mode != ModeLive || !errors.As(err, &stated) {
		return err
	}
	return fmt.Errorf("%w: in live mode a write's stated failure is not trusted to mean nothing was sent: %s",
		wire.ErrNoAnswer, stated.Message)
}

// afterError sorts a failed attempt. No answer means the write may have reached the provider, so it is never a failure
// and only a same-id retry or a person can resolve it. An answer that says it failed may be retried under the same id.
func (w *writer) afterError(ctx context.Context, attempt int, err error) (store.StepResult, bool) {
	err = w.statedInLive(err)
	if errors.Is(err, wire.ErrNoAnswer) {
		w.unknown = true
		w.update(store.OpUnknown)
		if w.sameIDRetryAllowed(ctx, attempt) && w.r.backoff(ctx, w.a.step, attempt) == nil {
			return store.StepResult{}, true
		}
		return w.park(attempt), false
	}
	w.update(store.OpFailed)
	w.reconciled(store.OpFailed, attempt)
	if attempt >= stepplan.Tries(w.a.step) || !wire.Retryable(err) {
		return failureOf(err, attempt), false
	}
	if waited := w.r.backoff(ctx, w.a.step, attempt); waited != nil {
		return interrupted(err, waited, attempt), false
	}
	return store.StepResult{}, true
}

func (w *writer) sameIDRetryAllowed(ctx context.Context, attempt int) bool {
	declared := w.a.step.Idempotency
	if declared == nil || !declared.Supported || declared.Retention.IsZero() || ctx.Err() != nil {
		return false
	}
	age := w.r.e.options.Clock.Now().Sub(w.firstSent)
	return age <= declared.Retention.Value && attempt < max(stepplan.Tries(w.a.step), unknownRetries)
}

func (w *writer) park(attempt int) store.StepResult {
	w.r.custom(w.a, events.NameRunParked, map[string]any{
		keyStep: ref(w.a), keyOperation: w.operation, keyDigest: w.sent, keyReason: parkedReason(w.a.step),
	})
	return store.StepResult{
		Status: events.StatusParked, Attempt: attempt, NoFallback: true,
		Error: "the write was sent and no answer came back, a person must say whether it happened",
	}
}

func parkedReason(s *plan.Step) string {
	return "the guard does not know whether " + s.Tool + " took effect"
}
