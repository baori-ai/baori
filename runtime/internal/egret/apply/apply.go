// Package apply is the connector's apply pipeline. It has two inputs and keeps them apart.
//
// The trimmed C9 sync reply (AF-D164) carries only the Egret statement and a rotation of the statement key. Apply
// verifies the statement under the pinned statement key, refuses one that is older or expired, records it and shows
// it in observed state; nothing in it starts, stops or changes a release. A rotation is taken only for the statement
// key.
//
// The runtime road carries the desired state the person's laptop signed. Desired gives the one verify, check, gate and
// execute path (seams.DesiredRunner) the road handler hands an upload to, after it checked the signer, environment and
// sequence. A desired state passes the policy check and the release gate before the executor runs anything in it.
//
// Every refusal is reported to a recorder by class and reason code; nothing in a refused document runs.
package apply

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The refusal classes the observed state counts. Release, policy and approval are the chain classes.
const (
	ClassDocument  = "document"
	ClassSignature = "signature"
	ClassAction    = "action"
	ClassReplay    = "replay"
	ClassRelease   = chain.ClassRelease
	ClassPolicy    = chain.ClassPolicy
	ClassApproval  = chain.ClassApproval
)

// The outcome codes a document reaches besides a refusal: applied, unchanged from the last applied, refused before and
// not counted again, a document naming another environment, and a run whose apply failed in passing.
const (
	CodeApplied     = "applied"
	CodeUnchanged   = "unchanged"
	CodeSeen        = "refused-before"
	CodeEnvironment = "document-environment"
	CodeRetry       = "retry-next-sync"
)

// rememberRefused bounds how many refused documents are remembered so the same one is not counted on every sync.
const rememberRefused = 64

// Recorder counts and logs a refusal by its class and reason code.
type Recorder interface {
	Refused(class, code string)
}

// ReleaseRecorder is a Recorder that also keeps which release was refused, by its environment, digest and reason code,
// for the refused releases list of observed state. It is optional: a Recorder without it counts as it always did.
type ReleaseRecorder interface {
	RefusedRelease(environment, release, code string)
}

// Executor applies a desired state through the closed action list; egret.Executor is the production one.
type Executor interface {
	Apply(egret.DesiredState) []egret.Report
}

// Outcome is what happened to one document of a reply: its stream and a code.
type Outcome struct {
	Stream Stream
	Code   string
}

// Stream names the document of a sync reply an outcome is about.
type Stream string

// The documents a trimmed sync reply carries.
const (
	StatementStream Stream = "statement"
	RotationStream  Stream = "key_rotation"
)

// Pipeline holds what every apply needs: the pinned keys, the durable store, the executor, the clock, the recorder, and
// the environment the connector serves.
type Pipeline struct {
	Pinned      egret.Pinned
	Store       egret.Store
	Executor    Executor
	Clock       seams.Clock
	Record      Recorder
	Environment string
	// Audience is who a statement must be for: this server's name, the one serverid.Name gives, which is also the
	// name Egret is told and the viewing link is checked against, and this server's project once a trust policy in
	// force names one. A statement for another server, or another project once there is one, is refused with
	// statement-audience-mismatch before it is recorded. The connector wiring sets it; with no server here and no
	// ServerID it fails closed and every statement is refused.
	Audience egret.StatementAudience
	// ServerID is this server's enrolled id, the server fingerprint Egret knows it by. A statement addressed to it is
	// taken like one addressed to Audience's server, under the same project check, so a server with no reported name
	// still takes Egret's statements. Empty adds nothing.
	ServerID string
	// Root is the trusted root this build ships; nil reads the shipped one. A root the trusted-root road installed and
	// persisted stays in force over a shipped root with a lower or equal serial.
	Root *TrustedRoot
	// Roots gives the trusted root in force when another pipeline keeps it: the deploy route's pipeline reads the main
	// pipeline's CurrentRoot, so a root the trusted-root road rotated applies to deploys too. Nil reads this
	// pipeline's own state; a nil root fails closed.
	Roots func() *TrustedRoot
	// PolicyCheck checks the trust policy a desired state names; nil checks none. The connector wiring always binds it.
	PolicyCheck chain.PolicyCheck
	// ReleaseGate admits the release a desired state names; nil admits any. The connector wiring always binds it.
	ReleaseGate chain.ReleaseGate
	// Statements is the log each accepted Egret statement is recorded in besides the state; nil records in the state.
	Statements road.StatementLog
	// Tries counts consecutive failed tries of a non-production environment; nil counts none.
	Tries road.TryCounter
	// Stage is told each progress stage a road release reaches while it runs; nil runs the whole list at once.
	Stage StageReporter
	// C9 counts what the trimmed C9 refused; nil counts nothing.
	C9 *C9Refused
	// Dir is the folder the desired uploads that ran are kept in for a rollback; empty keeps them in memory.
	Dir     string
	mu      sync.Mutex
	refused map[string]bool
	kept    map[string]kept
}

// Run is the shape the connector loop calls on every accepted reply.
func (p *Pipeline) Run(ctx context.Context, reply egret.Reply) {
	_ = p.Apply(ctx, reply)
}

// Apply takes one accepted sync reply through the statement path and gives the outcome of each document it carried:
// a key rotation first, so a rotation lost while the server was offline is recovered before the statement signed by
// the new key is read, then the statement. A pending connector applies nothing.
func (p *Pipeline) Apply(ctx context.Context, reply egret.Reply) []Outcome {
	p.mu.Lock()
	defer p.mu.Unlock()
	state, err := p.Store.Load()
	if err != nil || state.Trust != egret.Confirmed {
		return nil
	}
	before := cloneState(state)
	state.Reconciling = reply.Reconcile
	pinned := p.Pinned.WithRotations(state.Rotations)
	var outcomes []Outcome
	var code string
	if reply.KeyRotation != "" {
		state, pinned, code = p.rotate(state, pinned, reply.KeyRotation)
		outcomes = append(outcomes, Outcome{Stream: RotationStream, Code: code})
	}
	if reply.Statement != "" {
		state, code = p.statement(ctx, state, pinned, reply.Statement)
		outcomes = append(outcomes, Outcome{Stream: StatementStream, Code: code})
	}
	if !reflect.DeepEqual(state, before) {
		_ = p.Store.Save(state)
	}
	return outcomes
}

// rotate takes a rotation of the statement key. One applied before is unchanged, as Egret sends it again until the
// server reports the new key; one refused before is not counted again.
func (p *Pipeline) rotate(state egret.State, pinned egret.Pinned, token string) (egret.State, egret.Pinned, string) {
	hash := hashOf(token)
	for _, applied := range state.Rotations {
		if applied.Hash == hash {
			return state, pinned, CodeUnchanged
		}
	}
	if p.refused[hash] {
		return state, pinned, CodeSeen
	}
	rotated, applied, err := pinned.Rotate(token, p.Clock.Now(), int64(state.Rotation))
	if err != nil {
		class, code := classOf(err)
		p.C9.keyRotation()
		return state, pinned, p.refuse(hash, class, code)
	}
	applied.Hash = hash
	state.Rotations = append(state.Rotations, applied)
	state.Rotation = egret.Seq(applied.Sequence)
	return state, rotated, CodeApplied
}

// refuse remembers a refused document so it is counted once, and records the refusal.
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

// refusedRelease tells a recorder that keeps releases which release of a desired state was refused and why. A recorder
// that does not keep them is skipped.
func (p *Pipeline) refusedRelease(desired egret.DesiredState, code string) {
	if keeper, ok := p.Record.(ReleaseRecorder); ok {
		keeper.RefusedRelease(desired.Environment, desired.ReleaseDigest, code)
	}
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

// PayloadOf reads the payload of a held envelope the pipeline verified when it applied it, or nothing for an empty or
// broken one. It never reads a document that has not been verified.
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

// cloneState copies the parts of a state an apply changes in place, so the before and after compare.
func cloneState(state egret.State) egret.State {
	state.Rotations = append([]egret.Rotated(nil), state.Rotations...)
	if state.Statement != nil {
		held := *state.Statement
		state.Statement = &held
	}
	return state
}
