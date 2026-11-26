package policy

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// ErrNoPolicy marks a chain step on a server that holds no trust policy yet.
var ErrNoPolicy = errors.New(
	"this server holds no trust policy yet; enrol it with the install command Baori wrote, then send the policy again")

// Keeper runs the chain against the policy store: it checks a policy, appends it, keeps the break glass record and
// writes an audit record of every acceptance, refusal and break glass. Clock is the connector's own clock.
type Keeper struct {
	Chain *Chain
	Store *Store
	Audit *chain.AuditLog
	Clock func() time.Time
}

// Offer takes the next policy as the exact bytes of its Sigstore bundle. A policy the store already holds is
// returned with stored false and nothing changes; an accepted one is appended and returned with stored true.
func (k *Keeper) Offer(bundle []byte) (signed chain.Signed, stored bool, err error) {
	current, err := k.current()
	if err != nil {
		return chain.Signed{}, false, err
	}
	if held, ok, err := k.heldFor(bundle); err != nil || ok {
		return held, false, err
	}
	signed, err = k.Chain.Accept(current, bundle, k.Clock())
	if err != nil {
		return chain.Signed{}, false, k.refused(current, bundle, err)
	}
	if err := k.Store.Append(signed); err != nil {
		return chain.Signed{}, false, fmt.Errorf("storing the accepted policy: %w", err)
	}
	return signed, true, errors.Join(k.record(chain.EventPolicyAccepted, current.Policy, signed), k.pause(current, signed))
}

// Glass runs break glass on the server itself: it checks the policy, appends it, records the hold and the audit
// record, and returns the devices to warn and the end of the production hold.
func (k *Keeper) Glass(bundle []byte) (Glass, error) {
	current, err := k.current()
	if err != nil {
		return Glass{}, err
	}
	now := k.Clock()
	glass, err := k.Chain.BreakGlass(current, bundle, now)
	if err != nil {
		return Glass{}, k.refused(current, bundle, err)
	}
	if err := k.Store.Append(glass.Signed); err != nil {
		return Glass{}, fmt.Errorf("storing the break glass policy: %w", err)
	}
	if err := k.Store.RecordGlass(glass, now); err != nil {
		return Glass{}, err
	}
	return glass, k.record(chain.EventBreakGlass, glass.Policy, glass.Signed)
}

// Hold refuses production with production-break-glass-hold until HoldFor after the last break glass; staging never
// calls it.
func (k *Keeper) Hold() error {
	until, err := k.Store.HeldUntil()
	if err != nil {
		return err
	}
	return Hold(until, k.Clock())
}

func (k *Keeper) current() (Current, error) {
	history, err := k.Store.History()
	if err != nil {
		return Current{}, err
	}
	current, ok, err := k.Chain.CurrentOf(history)
	if err != nil {
		return Current{}, err
	}
	if !ok {
		return Current{}, ErrNoPolicy
	}
	return forgetRestored(current), nil
}

func (k *Keeper) heldFor(bundle []byte) (chain.Signed, bool, error) {
	payload, err := claimedPayload(bundle)
	if err != nil {
		return chain.Signed{}, false, err
	}
	return k.Store.Accepted(chain.DigestOf(payload))
}

func (k *Keeper) refused(current Current, bundle []byte, cause error) error {
	code, ok := refusalCode(cause)
	if !ok {
		return cause
	}
	record := chain.AuditRecord{At: k.Clock(), Event: chain.EventPolicyRefused, Code: code}
	if payload, err := claimedPayload(bundle); err == nil {
		record.Digest = chain.DigestOf(payload)
	}
	if envelope, err := dsse.EnvelopeOfBundle(bundle); err == nil && len(envelope.Signatures) > 0 {
		record.KeyID = envelope.Signatures[0].KeyID
		record.Person = personOf(current.Policy, record.KeyID)
	}
	return errors.Join(cause, k.Audit.Record(record))
}

func (k *Keeper) record(event string, policy contract.TrustPolicy, signed chain.Signed) error {
	record := chain.AuditRecord{At: k.Clock(), Event: event, Digest: signed.Digest}
	if len(signed.Signers) > 0 {
		record.KeyID = signed.Signers[0]
		record.Person = personOf(policy, record.KeyID)
	}
	return k.Audit.Record(record)
}

// refusalCode is the named code of a chain or signature refusal, and false for any other error.
func refusalCode(err error) (string, bool) {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code, true
	}
	var signature *dsse.Refusal
	if errors.As(err, &signature) {
		return string(signature.Code), true
	}
	return "", false
}

func personOf(policy contract.TrustPolicy, keyID string) string {
	for _, key := range policy.Keys {
		if string(key.KeyID) == keyID {
			return string(key.Person)
		}
	}
	return ""
}

// Appended starts the team-of-two pause for a policy the policy route appended itself (the route checks and appends
// through the store, not through Offer): it reads the policy in force before that one and records the removal it
// starts, if any. A policy the store does not hold, or the first one, starts nothing.
func (k *Keeper) Appended(signed chain.Signed) error {
	history, err := k.Store.History()
	if err != nil {
		return err
	}
	index := slices.IndexFunc(history, func(one chain.Signed) bool { return one.Digest == signed.Digest })
	if index <= 0 {
		return nil
	}
	before, found, err := k.Chain.CurrentOf(history[:index])
	if err != nil || !found {
		return err
	}
	// The stored copy carries no verified signers; the policy route hands on the one it verified, which does.
	held := history[index]
	held.Signers = signed.Signers
	return k.pause(before, held)
}
