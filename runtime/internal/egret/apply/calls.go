package apply

import (
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/peers"
)

// The outcome codes of the calls list besides applied and a refusal: no runtime to hand it to, and a hand-over that
// failed and is tried again on the next sync.
const (
	CodeNoCalls     = "calls-not-served"
	CodeUndelivered = "calls-undelivered"
)

// CallsSink is where a verified who-may-call-whom list is handed: the file the runtime's calls between agents offer to
// their list, which verifies it again once per version. peers.FileStore is the production one.
type CallsSink interface {
	Save(token string) error
}

// calls takes the signed who-may-call-whom list of a reply: checked against the pinned document keys, never older than
// the last applied, of the calls-list shape and contract version, held while a reconcile case is open since a list may
// widen who may call, then handed to the runtime. Only a list handed over advances the calls mark.
func (p *Pipeline) calls(state egret.State, reconcile *egret.Case, token string) (egret.State, string) {
	if p.Calls == nil {
		return state, CodeNoCalls
	}
	payload, seq, hash, code := p.verify(state.Calls, token)
	if payload == nil {
		return state, code
	}
	var list peers.Document
	if code := p.read(payload, &list, hash); code != "" {
		return state, code
	}
	if code := p.check(list.ContractVersion, p.Environment, hash); code != "" {
		return state, code
	}
	if !reconcile.Admits(egret.Widening) {
		return state, CodeHeld
	}
	if err := p.Calls.Save(token); err != nil {
		if p.Record != nil {
			p.Record.Refused(ClassAction, CodeUndelivered)
		}
		return state, CodeUndelivered
	}
	return state.Applied(egret.CallsStream, seq, hash), CodeApplied
}
