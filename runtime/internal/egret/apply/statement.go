package apply

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// statement takes the Egret statement of a reply: unchanged when it is the one recorded, not counted again when it was
// refused before, otherwise verified under the statement key and for this server, by its name or its enrolled id, and
// its project once it has one (statement-audience-mismatch for another, or when it has neither), refused with
// statement-old when its audit checkpoint sequence is not above the last recorded, and recorded. Recording changes
// nothing that runs: no release, policy or reach reads it.
func (p *Pipeline) statement(ctx context.Context, state egret.State, pinned egret.Pinned, token string) (egret.State,
	string,
) {
	hash := hashOf(token)
	if state.Statement != nil && hashOf(state.Statement.Envelope) == hash {
		return state, CodeUnchanged
	}
	if p.refused[hash] {
		return state, CodeSeen
	}
	now := p.Clock.Now()
	verified, statement, err := p.verifyStatement(pinned, token, now)
	if err != nil {
		class, code := classOf(err)
		p.C9.statement()
		return state, p.refuse(hash, class, code)
	}
	checkpoint := statement.AuditCheckpoint.Sequence
	if state.Statement != nil && checkpoint <= state.Statement.Sequence {
		p.C9.statement()
		return state, p.refuse(hash, ClassDocument, chain.CodeStatementOld)
	}
	held := egret.HeldStatement{
		Envelope: token, Sequence: checkpoint, Digest: digestOf(verified.Payload), KeyID: verified.KeyID,
		IssuedAt: verified.Fresh.IssuedAt, ExpiresAt: verified.Fresh.ExpiresAt, CompanyState: statement.CompanyState,
		AppliedAt: now.Unix(),
	}
	if code := p.logged(ctx, held, hash); code != "" {
		return state, code
	}
	state.Statement = &held
	return state, CodeApplied
}

// verifyStatement verifies a statement for this server: for the name Audience holds, else for the enrolled ServerID
// under the same project. With neither, the audience is unset and the statement is refused statement-audience-mismatch.
func (p *Pipeline) verifyStatement(pinned egret.Pinned, token string, now time.Time) (egret.Verified,
	egret.EgretStatement, error,
) {
	verified, statement, err := egret.VerifyStatementFor(pinned, p.Audience, token, now)
	if !errors.Is(err, egret.ErrStatementAudience) || p.ServerID == "" || p.ServerID == p.Audience.Server {
		return verified, statement, err
	}
	byID := p.Audience
	byID.Server = p.ServerID
	return egret.VerifyStatementFor(pinned, byID, token, now)
}

// logged records a statement in the statement log, when there is one: statement-old when the log holds a newer one,
// CodeRetry when the log cannot record, nothing when it is recorded.
func (p *Pipeline) logged(ctx context.Context, held egret.HeldStatement, hash string) string {
	if p.Statements == nil {
		return ""
	}
	err := p.Statements.Record(ctx, statementOf(held))
	switch {
	case err == nil:
		return ""
	case errors.Is(err, road.ErrOld):
		p.C9.statement()
		return p.refuse(hash, ClassDocument, chain.CodeStatementOld)
	default:
		return CodeRetry
	}
}

// statementOf is a recorded statement as the statement log holds it.
func statementOf(held egret.HeldStatement) road.Statement {
	issued, _ := time.Parse(time.RFC3339Nano, held.IssuedAt)
	expires, _ := time.Parse(time.RFC3339Nano, held.ExpiresAt)
	return road.Statement{
		Sequence: held.Sequence, Digest: held.Digest, KeyID: held.KeyID, IssuedAt: issued, ExpiresAt: expires,
		CompanyState: held.CompanyState,
	}
}

// Observed is the statement block of observed state: the audit checkpoint sequence, digest and applied time of the
// last statement recorded, or nil before the first.
func (p *Pipeline) Observed() *egret.ObservedStatement {
	state, err := p.Store.Load()
	if err != nil || state.Statement == nil {
		return nil
	}
	held := state.Statement
	return &egret.ObservedStatement{Sequence: held.Sequence, Digest: held.Digest, AppliedAt: held.AppliedAt}
}

// signIn is the part of an identity statement a console sign-in reads: its attempt binding and freshness.
type signIn struct {
	Attempt string `json:"attempt"`
	egret.Freshness
}

// SignIn gives the console sign-in identity of the last recorded statement for one sign-in attempt. The identity keeps
// its own 5-minute expiry inside a statement that may live an hour: a sign_in past its window is refused with
// document-window even while the statement is fresh, one for another attempt with identity-mismatch, and a statement
// with no sign_in, or none recorded, with document-shape.
func (p *Pipeline) SignIn(attempt string) (json.RawMessage, error) {
	state, err := p.Store.Load()
	if err != nil || state.Statement == nil {
		return nil, egret.ErrShape
	}
	statement, err := egret.ReadEgretStatement(PayloadOf(state.Statement.Envelope))
	if err != nil || len(statement.SignIn) == 0 {
		return nil, egret.ErrShape
	}
	var identity signIn
	if json.Unmarshal(statement.SignIn, &identity) != nil {
		return nil, egret.ErrShape
	}
	if err := identity.Within(p.Clock.Now(), egret.LifetimeOf(dsse.PayloadTypeC9IdentityStatement)); err != nil {
		return nil, egret.ErrWindow
	}
	if identity.Attempt != attempt {
		return nil, egret.Refusal{Code: string(dsse.CodeIdentityMismatch)}
	}
	return statement.SignIn, nil
}

// C9Refused counts what the trimmed C9 refused: replies carrying a removed field, statements and key rotations. It is
// the c9_refused block of observed state. The zero value counts from nothing; a nil one counts nothing.
type C9Refused struct {
	mu     sync.Mutex
	counts egret.ObservedC9Refused
}

// Reply counts a refused sync reply when it carried a removed field; any other refusal is not a C9 field refusal. It
// fits the connector's Refused hook beside the refusal recorder.
func (c *C9Refused) Reply(err error) {
	if c == nil || !errors.Is(err, egret.ErrFieldRefused) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counts.Fields++
}

func (c *C9Refused) statement() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counts.Statements++
}

func (c *C9Refused) keyRotation() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counts.KeyRotations++
}

// Block gives the counts as the observed-state block, nil before anything was refused.
func (c *C9Refused) Block() *egret.ObservedC9Refused {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.counts == (egret.ObservedC9Refused{}) {
		return nil
	}
	counts := c.counts
	return &counts
}
