package apply

import (
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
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

// calls takes the signed who-may-call-whom list of a reply: a DSSE envelope with the calls-list payload type checked
// against the pinned document keys, of the calls-list shape, in its window and contract version, with a nonce not seen
// and a sequence above the last accepted, held while a reconcile case is open since a list may widen who may call,
// then handed to the runtime as the envelope received. Only a list handed over advances the calls mark.
func (p *Pipeline) calls(state egret.State, reconcile *egret.Case, token string) (egret.State, string) {
	if p.Calls == nil {
		return state, CodeNoCalls
	}
	var list egret.CallsList
	verified, hash, code := p.verify(state.Calls, dsse.PayloadTypeC9CallsList, token, &list)
	if code != "" {
		return state, code
	}
	if code := p.check(list.ContractVersion, p.Environment, hash); code != "" {
		return state, code
	}
	if code := p.admit(state, verified, hash); code != "" {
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
	return p.accepted(state, egret.CallsStream, verified, hash), CodeApplied
}
