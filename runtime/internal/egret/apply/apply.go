// Package apply is the connector's one apply pipeline per sync reply (Egret build-brief section 36): each signed
// document the reply carries is a DSSE envelope checked, in this order, for its payload type and signature under the
// pinned keys, its shape, its window, its contract version and environment, a nonce seen before and a sequence not
// above the last accepted for its enrolment, signer and type; then held back while a reconcile case is open if it
// would widen anything, then run through the closed action list, and only after a successful apply does the state
// advance and get persisted. A desired state passes the chain seams, the policy check and then the release gate,
// before the executor runs anything in it. A compact JWS is refused with jws-refused. Every refusal is reported to a
// recorder by class and reason code; nothing in a refused document runs.
package apply

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The refusal classes the observed state counts. Release, policy and approval are the chain classes of
// observed-state 1.1.0.
const (
	ClassDocument  = "document"
	ClassSignature = "signature"
	ClassAction    = "action"
	ClassReplay    = "replay"
	ClassRelease   = chain.ClassRelease
	ClassPolicy    = chain.ClassPolicy
	ClassApproval  = chain.ClassApproval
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
	Calls CallsSink
	// Root is the trusted root this build ships; nil reads the shipped one. A root a refresh installed and persisted
	// stays in force over a shipped root with a lower or equal serial.
	Root *TrustedRoot
	// PolicyCheck checks the trust policy a desired state names; nil checks none. The connector wiring always binds it.
	PolicyCheck chain.PolicyCheck
	// ReleaseGate admits the release a desired state names; nil admits any. The connector wiring always binds it.
	ReleaseGate chain.ReleaseGate
	mu          sync.Mutex
	refused     map[string]bool
	waiting     map[string]string
}

// Run is the shape the connector loop calls on every accepted reply.
func (p *Pipeline) Run(ctx context.Context, reply egret.Reply) {
	_ = p.Apply(ctx, reply)
}

// Apply takes one accepted sync reply through the pipeline and gives the outcome of each document it carried. A pending
// connector applies nothing. A reply asking for reconcile opens the case and a later reply without the ask closes it,
// the owner having answered on Egret.
func (p *Pipeline) Apply(ctx context.Context, reply egret.Reply) []Outcome {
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
		state, code = p.desired(ctx, state, incoming{reply: reply, reconcile: &reconcile})
		outcomes = append(outcomes, Outcome{Stream: egret.DesiredStream, Code: code})
	}
	if reply.Calls != "" {
		state, code = p.calls(state, &reconcile, reply.Calls)
		outcomes = append(outcomes, Outcome{Stream: egret.CallsStream, Code: code})
	}
	if !reflect.DeepEqual(state, before) {
		_ = p.Store.Save(state)
	}
	return outcomes
}

// incoming is the reply a desired state came in and the reconcile case of this apply.
type incoming struct {
	reply     egret.Reply
	reconcile *egret.Case
}

func (p *Pipeline) desired(ctx context.Context, state egret.State, in incoming) (egret.State, string) {
	reply := in.reply
	var desired egret.DesiredState
	verified, hash, code := p.verify(state.Desired, dsse.PayloadTypeC9DesiredState, reply.Desired, &desired)
	if code != "" {
		return state, code
	}
	if code := p.check(desired.ContractVersion, desired.Environment, hash); code != "" {
		return state, code
	}
	if code := p.admit(state, verified, hash); code != "" {
		return state, code
	}
	root, code := p.refreshRoot(state, desired.TrustedRootRef, reply.TrustedRoot, hash)
	if code != "" {
		return state, code
	}
	if !in.reconcile.Admits(desiredChange(desired)) {
		return state, CodeHeld
	}
	if code, ok := p.gate(ctx, desired, reply); !ok {
		return state, code
	}
	if code := p.execute(desired, hash); code != "" {
		return state, code
	}
	state = p.accepted(state, egret.DesiredStream, verified, hash)
	state.TrustedRoot = root
	state.Held.DesiredToken, state.Held.DesiredSeq = reply.Desired, egret.Seq(verified.Fresh.Sequence)
	state.Held.DesiredHash = digestOf(verified.Payload)
	return state, CodeApplied
}

// execute runs a desired state through the executor and gives the code of its first report that was not applied: a
// lasting refusal is remembered and counted, any other is tried again on the next sync.
func (p *Pipeline) execute(desired egret.DesiredState, hash string) string {
	for _, report := range p.Executor.Apply(desired) {
		if report.Code == egret.CodeApplied {
			continue
		}
		if !slices.Contains(lastingRefusals(), report.Code) {
			return CodeRetry
		}
		return p.refuse(hash, ClassAction, report.Code)
	}
	return ""
}

func (p *Pipeline) snapshot(state egret.State, reconcile *egret.Case, token string) (egret.State, string) {
	var next egret.PermissionSnapshot
	verified, hash, code := p.verify(state.Snapshot, dsse.PayloadTypeC9PermissionSnapshot, token, &next)
	if code != "" {
		return state, code
	}
	if code := p.check(next.ContractVersion, next.Environment, hash); code != "" {
		return state, code
	}
	if code := p.admit(state, verified, hash); code != "" {
		return state, code
	}
	var before egret.PermissionSnapshot
	_ = json.Unmarshal(PayloadOf(state.Held.SnapshotToken), &before)
	if !reconcile.Admits(egret.Classify(before, next)) {
		return state, CodeHeld
	}
	state = p.accepted(state, egret.SnapshotStream, verified, hash)
	state.Held.SnapshotToken, state.Held.SnapshotSeq = token, egret.Seq(verified.Fresh.Sequence)
	state.Held.SnapshotHash = digestOf(verified.Payload)
	return state, CodeApplied
}

// verify checks one envelope: unchanged from the last applied, refused before, or through egret.VerifyDocument for its
// payload type, shape and window. It gives the verified document, the hash of the envelope text and a code on a stop.
func (p *Pipeline) verify(last egret.Mark, pt dsse.PayloadType, token string, into any) (egret.Verified, string,
	string,
) {
	hash := hashOf(token)
	if hash == last.Hash {
		return egret.Verified{}, hash, CodeUnchanged
	}
	if p.refused[hash] {
		return egret.Verified{}, hash, CodeSeen
	}
	verified, err := egret.VerifyDocument(p.Pinned, pt, token, p.Clock.Now(), into)
	if err != nil {
		class, code := classOf(err)
		return egret.Verified{}, hash, p.refuse(hash, class, code)
	}
	return verified, hash, ""
}

// admit refuses a document whose nonce was seen before (document-replay) or whose sequence is not above the last
// accepted for the enrolment, signer and document type (document-older).
func (p *Pipeline) admit(state egret.State, verified egret.Verified, hash string) string {
	if err := state.Ledger.Admit(state.Enrolment, verified, p.Clock.Now()); err != nil {
		class, code := classOf(err)
		return p.refuse(hash, class, code)
	}
	return ""
}

// accepted advances the stream's mark and records the document's nonce and sequence in the ledger.
func (p *Pipeline) accepted(state egret.State, kind egret.Kind, verified egret.Verified, hash string) egret.State {
	state.Ledger = state.Ledger.Record(state.Enrolment, verified, p.Clock.Now())
	return state.Applied(kind, egret.Seq(verified.Fresh.Sequence), hash)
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
	delete(p.waiting, hash)
	if p.Record != nil {
		p.Record.Refused(class, code)
	}
	return code
}

// classOf sorts a refusal into its class and reason code.
func classOf(err error) (string, string) {
	var refusal egret.Refusal
	if !errors.As(err, &refusal) {
		return ClassDocument, egret.ErrShape.Code
	}
	return ClassOf(refusal.Code), refusal.Code
}

// ClassOf is the class the observed state counts a refusal code under: a dsse signature code under Signature, a
// replayed nonce under Replay, a chain code under its chain class (policy, release or approval), and a document that
// did not read, was outside its window, was not newer than the last accepted or was on another contract version under
// Document.
func ClassOf(code string) string {
	if class, ok := chain.ClassOf(code); ok {
		return class
	}
	switch {
	case egret.IsSignatureCode(code):
		return ClassSignature
	case code == egret.ErrReplay.Code:
		return ClassReplay
	default:
		return ClassDocument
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

// PayloadOf reads the payload of a held envelope the pipeline verified when it applied it, or nothing for an empty or
// broken one. It never reads a document that has not passed egret.VerifyDocument.
func PayloadOf(envelope string) []byte {
	var held dsse.Envelope
	if envelope == "" || json.Unmarshal([]byte(envelope), &held) != nil {
		return nil
	}
	payload, ok := dsse.StrictBase64(held.Payload)
	if !ok {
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

// digestOf is the digest of exact payload bytes, as the sync report names the last applied documents.
func digestOf(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}
