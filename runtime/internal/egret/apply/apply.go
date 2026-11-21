// Package apply is the connector's one apply pipeline per sync reply (Egret build-brief section 36): each signed
// document the reply carries is checked for its signature against the pinned keys, then that it is newer than the last
// applied of its stream, then held back while a reconcile case is open if it would widen anything, then run through
// the closed action list, and only after a successful apply does State.Applied advance and get persisted. Every
// refusal is reported to a recorder by class and reason code; nothing in a refused document runs.
package apply

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The refusal classes the observed state counts.
const (
	ClassDocument  = "document"
	ClassSignature = "signature"
	ClassAction    = "action"
	ClassReplay    = "replay"
)

// The outcome codes a document reaches besides a refusal: applied, unchanged from the last applied, held back while a
// reconcile case is open, refused before and not counted again, a document naming another environment, and a document
// whose apply failed in passing and is tried again on the next sync.
const (
	CodeApplied     = "applied"
	CodeUnchanged   = "unchanged"
	CodeHeld        = "reconcile-held"
	CodeSeen        = "refused-before"
	CodeEnvironment = "document-environment"
	CodeRetry       = "retry-next-sync"
)

// lastingRefusals are the executor codes that refuse the document itself, so the same document is refused again on
// every sync and is remembered and counted once. Any other code, such as an engine that failed to start a container,
// is a passing failure: the document is neither remembered nor counted, and the next sync tries it again.
func lastingRefusals() []string {
	return []string{egret.CodeActionOffList, egret.CodeImageRefused, egret.CodeRegistryBad}
}

// rememberRefused bounds how many refused documents are remembered so the same one is not counted on every sync.
const rememberRefused = 64

// Recorder counts and logs a refusal by its class and reason code.
type Recorder interface {
	Refused(class, code string)
}

// Executor applies a desired state through the closed action list; egret.Executor is the production one.
type Executor interface {
	Apply(egret.DesiredState) []egret.Report
}

// Outcome is what happened to one document of a reply: its stream and a code.
type Outcome struct {
	Stream egret.Kind
	Code   string
}

// Pipeline holds what every apply needs: the pinned keys, the durable store, the executor, the clock, the recorder, and
// the environment the connector serves.
type Pipeline struct {
	Pinned      egret.Pinned
	Store       egret.Store
	Executor    Executor
	Clock       seams.Clock
	Record      Recorder
	Environment string
	// Calls is where the verified who-may-call-whom list is handed. Nil serves no calls between agents.
	Calls   CallsSink
	mu      sync.Mutex
	refused map[string]bool
}

// Run is the shape the connector loop calls on every accepted reply.
func (p *Pipeline) Run(ctx context.Context, reply egret.Reply) {
	_ = p.Apply(ctx, reply)
}

// Apply takes one accepted sync reply through the pipeline and gives the outcome of each document it carried. A pending
// connector applies nothing. A reply asking for reconcile opens the case and a later reply without the ask closes it,
// the owner having answered on Egret.
func (p *Pipeline) Apply(_ context.Context, reply egret.Reply) []Outcome {
	p.mu.Lock()
	defer p.mu.Unlock()
	state, err := p.Store.Load()
	if err != nil || state.Trust != egret.Confirmed {
		return nil
	}
	before := state
	state.Reconciling = reply.Reconcile
	reconcile := egret.Case{}
	if state.Reconciling {
		reconcile.Open()
	}
	var outcomes []Outcome
	var code string
	if reply.Snapshot != "" {
		state, code = p.snapshot(state, &reconcile, reply.Snapshot)
		outcomes = append(outcomes, Outcome{Stream: egret.SnapshotStream, Code: code})
	}
	if reply.Desired != "" {
		state, code = p.desired(state, &reconcile, reply.Desired)
		outcomes = append(outcomes, Outcome{Stream: egret.DesiredStream, Code: code})
	}
	if reply.Calls != "" {
		state, code = p.calls(state, &reconcile, reply.Calls)
		outcomes = append(outcomes, Outcome{Stream: egret.CallsStream, Code: code})
	}
	if state != before {
		_ = p.Store.Save(state)
	}
	return outcomes
}

func (p *Pipeline) desired(state egret.State, reconcile *egret.Case, token string) (egret.State, string) {
	payload, seq, hash, code := p.verify(state.Desired, token)
	if payload == nil {
		return state, code
	}
	var desired egret.DesiredState
	if code := p.read(payload, &desired, hash); code != "" {
		return state, code
	}
	if code := p.check(desired.ContractVersion, desired.Environment, hash); code != "" {
		return state, code
	}
	if !reconcile.Admits(desiredChange(desired)) {
		return state, CodeHeld
	}
	for _, report := range p.Executor.Apply(desired) {
		if report.Code == egret.CodeApplied {
			continue
		}
		if !slices.Contains(lastingRefusals(), report.Code) {
			return state, CodeRetry
		}
		return state, p.refuse(hash, ClassAction, report.Code)
	}
	state = state.Applied(egret.DesiredStream, seq, hash)
	state.Held.DesiredToken, state.Held.DesiredSeq, state.Held.DesiredHash = token, seq, hash
	return state, CodeApplied
}

func (p *Pipeline) snapshot(state egret.State, reconcile *egret.Case, token string) (egret.State, string) {
	payload, seq, hash, code := p.verify(state.Snapshot, token)
	if payload == nil {
		return state, code
	}
	var next egret.PermissionSnapshot
	if code := p.read(payload, &next, hash); code != "" {
		return state, code
	}
	if code := p.check(next.ContractVersion, next.Environment, hash); code != "" {
		return state, code
	}
	var before egret.PermissionSnapshot
	_ = json.Unmarshal(PayloadOf(state.Held.SnapshotToken), &before)
	if !reconcile.Admits(egret.Classify(before, next)) {
		return state, CodeHeld
	}
	state = state.Applied(egret.SnapshotStream, seq, hash)
	state.Held.SnapshotToken, state.Held.SnapshotSeq, state.Held.SnapshotHash = token, seq, hash
	return state, CodeApplied
}

func (p *Pipeline) verify(last egret.Mark, token string) ([]byte, egret.Seq, string, string) {
	hash := hashOf(token)
	if hash == last.Hash {
		return nil, 0, hash, CodeUnchanged
	}
	if p.refused[hash] {
		return nil, 0, hash, CodeSeen
	}
	payload, seq, err := egret.VerifyDocument(p.Pinned, token, p.Clock.Now(), last.Seq)
	if err != nil {
		class, code := classOf(err)
		return nil, 0, hash, p.refuse(hash, class, code)
	}
	return payload, seq, hash, ""
}

func (p *Pipeline) read(payload []byte, into any, hash string) string {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return p.refuse(hash, ClassDocument, egret.ErrShape.Code)
	}
	return ""
}

func (p *Pipeline) check(version, environment, hash string) string {
	if version != egret.ContractVersion {
		return p.refuse(hash, ClassDocument, egret.ErrContractVersion.Code)
	}
	if p.Environment != "" && environment != p.Environment {
		return p.refuse(hash, ClassDocument, CodeEnvironment)
	}
	return ""
}

func (p *Pipeline) refuse(hash, class, code string) string {
	if p.refused == nil || len(p.refused) >= rememberRefused {
		p.refused = map[string]bool{}
	}
	p.refused[hash] = true
	if p.Record != nil {
		p.Record.Refused(class, code)
	}
	return code
}

// classOf sorts a verify refusal into its class and reason code: a signature no pinned key made, a replay or older
// document, or a document that did not read or was outside its window.
func classOf(err error) (string, string) {
	var refusal egret.Refusal
	if !errors.As(err, &refusal) {
		return ClassDocument, egret.ErrShape.Code
	}
	switch refusal {
	case egret.ErrSignature:
		return ClassSignature, refusal.Code
	case egret.ErrReplay, egret.ErrOlder:
		return ClassReplay, refusal.Code
	default:
		return ClassDocument, refusal.Code
	}
}

// desiredChange says whether a desired state only narrows what runs, stopping, draining, checking health and
// reporting, or may widen it. While a reconcile case is open only a narrowing re-applies by itself.
func desiredChange(desired egret.DesiredState) egret.Change {
	narrowing := []egret.Action{egret.ActionStop, egret.ActionDrain, egret.ActionHealth, egret.ActionReport}
	for _, action := range desired.Actions {
		if !slices.Contains(narrowing, action) {
			return egret.Widening
		}
	}
	return egret.Removal
}

// PayloadOf reads the payload of a held token the pipeline already verified, or nothing for an empty or broken one.
func PayloadOf(token string) []byte {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	return payload
}

// Current is the desired state last applied, read from the held document, or the zero value before the first.
func Current(store egret.Store) egret.DesiredState {
	var desired egret.DesiredState
	state, err := store.Load()
	if err != nil {
		return desired
	}
	_ = json.Unmarshal(PayloadOf(state.Held.DesiredToken), &desired)
	return desired
}

func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
