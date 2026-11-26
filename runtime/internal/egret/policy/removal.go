package policy

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// PauseFor is how long a team-of-two removal waits to be final: the break glass window, read from the same clock
// (AF-D89). Nobody can shorten it; only the remover can cancel it within it.
const PauseFor = HoldFor

// The audit events of a team-of-two removal: the notice for every key holder when it starts, its cancellation and
// its end.
const (
	EventRemovalPending   = "key-removal-pending"
	EventRemovalCancelled = "key-removal-cancelled"
	EventRemovalFinal     = "key-removal-final"
)

// The codes of a cancellation refused: no removal is waiting, and the signers are not the remover's own devices.
const (
	codeRemovalNotPending    = "policy-removal-not-pending"
	codeRemovalCancelRemover = "policy-removal-cancel-remover"
)

// The removal records kept beside the policy that removed the keys: the removal, its cancellation and its end.
const (
	removalSuffix   = ".removal.json"
	cancelledSuffix = ".removal-cancelled.json"
	finalSuffix     = ".removal-final.json"
)

// RemovedKey is a key paused while its removal waits to be final: its id and the person it belongs to.
type RemovedKey struct {
	KeyID  string `json:"key_id"`
	Person string `json:"person"`
}

// Removal is one team-of-two removal: the policy that removed the keys, the keys, the person who removed them, the
// key ids of their own devices that signed it, when it started and when it is final.
type Removal struct {
	Sequence int64        `json:"sequence"`
	Digest   string       `json:"digest"`
	Keys     []RemovedKey `json:"keys"`
	Remover  string       `json:"remover"`
	Signers  []string     `json:"signers"`
	Since    time.Time    `json:"since"`
	FinalAt  time.Time    `json:"final_at"`
}

// Pending reports whether the removal still waits to be final at now.
func (r Removal) Pending(now time.Time) bool {
	return now.Before(r.FinalAt)
}

// teamOfTwo reports whether a removal signed by strictSigners is the team-of-two removal: exactly two people hold
// strict keys and the strict presence signers are two or more devices of one of them.
func teamOfTwo(strictPeople []string, strictSigners []contract.TrustPolicyKeysItem) bool {
	return len(strictPeople) == widenedBy && len(strictSigners) >= widenedBy && len(peopleOf(strictSigners)) == 1
}

// pausedBy lists the strict keys a policy removes under the team-of-two rule: a removal of the other person's keys by
// two devices of the remover, from a policy with exactly two people holding strict keys. It is empty for any other
// change, including three people, whom the two-people rule keeps.
func pausedBy(current, next contract.TrustPolicy, signers []string) []contract.TrustPolicyKeysItem {
	strictSigners := strictPresence(keysOf(current, signers))
	strictPeople := peopleOf(slices.DeleteFunc(slices.Clone(current.Keys), func(key contract.TrustPolicyKeysItem) bool {
		return !isStrict(key)
	}))
	if !teamOfTwo(strictPeople, strictSigners) {
		return nil
	}
	remover := peopleOf(strictSigners)[0]
	return slices.DeleteFunc(slices.Clone(current.Keys), func(key contract.TrustPolicyKeysItem) bool {
		return !isStrict(key) || keepsEntry(next, key) || personOfKey(key) == remover
	})
}

// removalOf is the removal a policy accepted at now starts, and false when it pauses nothing.
func removalOf(current Current, signed chain.Signed, next contract.TrustPolicy, now time.Time) (Removal, bool) {
	paused := pausedBy(current.Policy, next, signed.Signers)
	if len(paused) == 0 {
		return Removal{}, false
	}
	removal := Removal{
		Sequence: next.Sequence, Digest: signed.Digest, Since: now.UTC(), FinalAt: now.Add(PauseFor).UTC(),
		Signers: slices.Clone(signed.Signers),
		Remover: string(strictPresence(keysOf(current.Policy, signed.Signers))[0].Person),
	}
	for _, key := range paused {
		removal.Keys = append(removal.Keys, RemovedKey{KeyID: string(key.KeyID), Person: string(key.Person)})
	}
	return removal, true
}

// RemovalState is a recorded removal with what happened to it since.
type RemovalState struct {
	Removal
	Cancelled bool
	Settled   bool
}

// RecordRemoval writes the record of one team-of-two removal beside the policy that made it, write-once, so the end
// time cannot be moved.
func (s *Store) RecordRemoval(removal Removal) error {
	raw, err := json.Marshal(removal)
	if err != nil {
		return fmt.Errorf("encoding the removal record: %w", err)
	}
	return writeOnce(s.removalPath(removal, removalSuffix), raw)
}

// MarkCancelled records that a removal was cancelled by the policy with the digest, write-once.
func (s *Store) MarkCancelled(removal Removal, digest string, at time.Time) error {
	return s.mark(removal, cancelledSuffix, digest, at)
}

// MarkSettled records that a removal reached its end and was audited, write-once.
func (s *Store) MarkSettled(removal Removal, at time.Time) error {
	return s.mark(removal, finalSuffix, removal.Digest, at)
}

func (s *Store) mark(removal Removal, suffix, digest string, at time.Time) error {
	raw, err := json.Marshal(map[string]any{"digest": digest, "at": at.UTC()})
	if err != nil {
		return fmt.Errorf("encoding the removal mark: %w", err)
	}
	return writeOnce(s.removalPath(removal, suffix), raw)
}

func (s *Store) removalPath(removal Removal, suffix string) string {
	return filepath.Join(s.dir, nameOf(removal.Sequence, removal.Digest)+suffix)
}

// Removals lists every recorded removal, oldest first, each with whether it was cancelled and whether it was settled.
func (s *Store) Removals() ([]RemovalState, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("listing the policy folder: %w", err)
	}
	var states []RemovalState
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), removalSuffix) {
			continue
		}
		raw, err := s.readFile(entry.Name())
		if err != nil {
			return nil, fmt.Errorf("reading the removal record %s: %w", entry.Name(), err)
		}
		var state RemovalState
		if err := json.Unmarshal(raw, &state.Removal); err != nil {
			return nil, fmt.Errorf("the removal record %s does not read; restore it from a backup: %w", entry.Name(), err)
		}
		state.Cancelled = s.has(state.Removal, cancelledSuffix)
		state.Settled = s.has(state.Removal, finalSuffix)
		states = append(states, state)
	}
	slices.SortFunc(states, func(a, b RemovalState) int { return int(a.Sequence - b.Sequence) })
	return states, nil
}

func (s *Store) has(removal Removal, suffix string) bool {
	_, err := os.Stat(s.removalPath(removal, suffix))
	return err == nil
}

// PendingRemovals lists the removals not cancelled and not yet final at now.
func (s *Store) PendingRemovals(now time.Time) ([]Removal, error) {
	states, err := s.Removals()
	if err != nil {
		return nil, err
	}
	var pending []Removal
	for _, state := range states {
		if !state.Cancelled && state.Pending(now) {
			pending = append(pending, state.Removal)
		}
	}
	return pending, nil
}

// Paused lists the keys paused from production now, each with when its removal is final. A key paused by a removal
// that was cancelled or reached its end is not listed. It is the seams.PausedKeys of the gate.
func (k *Keeper) Paused(_ context.Context) ([]seams.PausedKey, error) {
	pending, err := k.Store.PendingRemovals(k.Clock())
	if err != nil {
		return nil, err
	}
	var paused []seams.PausedKey
	for _, removal := range pending {
		for _, key := range removal.Keys {
			paused = append(paused, seams.PausedKey{
				KeyID: key.KeyID, Person: key.Person, Since: removal.Since, FinalAt: removal.FinalAt,
			})
		}
	}
	return paused, nil
}

// RemovalsPending is the removals_pending block of observed state: how many key removals wait and the earliest time
// one is final, in Unix seconds. It is nil when none waits, and carries numbers alone.
func (k *Keeper) RemovalsPending(_ context.Context) *egret.ObservedRemovals {
	pending, err := k.Store.PendingRemovals(k.Clock())
	if err != nil || len(pending) == 0 {
		return nil
	}
	block := &egret.ObservedRemovals{}
	for _, removal := range pending {
		block.Count += len(removal.Keys)
		if at := removal.FinalAt.Unix(); block.EarliestFinalAt == 0 || at < block.EarliestFinalAt {
			block.EarliestFinalAt = at
		}
	}
	return block
}

// Cancel takes the policy that cancels a removal still waiting. It continues the chain, lists every paused key again
// as it was, is signed by the same devices that signed the removal and so by the remover alone, and is authorised
// like any other change. After the pause, with nothing waiting, it is refused.
func (c *Chain) Cancel(current Current, pending []Removal, bundle []byte, now time.Time) (chain.Signed, error) {
	if len(pending) == 0 {
		return chain.Signed{}, chain.Refuse(codeRemovalNotPending)
	}
	if err := refuseRemovedSigners(current.Removed, bundle); err != nil {
		return chain.Signed{}, err
	}
	payload, signers, err := verifyUnder(current.Policy, bundle)
	if err != nil {
		return chain.Signed{}, err
	}
	for _, removal := range pending {
		if !containsAll(signers, removal.Signers) {
			return chain.Signed{}, chain.Refuse(codeRemovalCancelRemover)
		}
	}
	paused := pausedIDs(pending)
	restoring := current
	restoring.Removed = slices.DeleteFunc(slices.Clone(current.Removed), func(id string) bool {
		return slices.Contains(paused, id)
	})
	next, err := c.next(restoring, payload, codeSequenceSkipped, codePreviousWrong)
	if err != nil {
		return chain.Signed{}, err
	}
	if err := checkClock(next, now); err != nil {
		return chain.Signed{}, err
	}
	if !restores(next, pending) {
		return chain.Signed{}, chain.Refuse(codeRemovalCancelRemover)
	}
	if err := authorise(restoring, next, signers, now); err != nil {
		return chain.Signed{}, err
	}
	return chain.Signed{Digest: chain.DigestOf(payload), Payload: payload, Bundle: bundle, Signers: signers}, nil
}

func containsAll(have, want []string) bool {
	for _, id := range want {
		if !slices.Contains(have, id) {
			return false
		}
	}
	return true
}

func pausedIDs(pending []Removal) []string {
	var ids []string
	for _, removal := range pending {
		for _, key := range removal.Keys {
			ids = append(ids, key.KeyID)
		}
	}
	return ids
}

// restores reports whether a policy lists every paused key again under its own person.
func restores(next contract.TrustPolicy, pending []Removal) bool {
	for _, removal := range pending {
		for _, key := range removal.Keys {
			if !slices.ContainsFunc(next.Keys, func(held contract.TrustPolicyKeysItem) bool {
				return string(held.KeyID) == key.KeyID && SamePerson(string(held.Person), key.Person)
			}) {
				return false
			}
		}
	}
	return true
}

// Cancel runs the cancellation on the server: it checks the policy, appends it, marks every waiting removal
// cancelled and writes an audit record. Only the remover, signing again with the same devices, passes, and only
// within the pause.
func (k *Keeper) Cancel(bundle []byte) (chain.Signed, error) {
	current, err := k.current()
	if err != nil {
		return chain.Signed{}, err
	}
	now := k.Clock()
	pending, err := k.Store.PendingRemovals(now)
	if err != nil {
		return chain.Signed{}, err
	}
	signed, err := k.Chain.Cancel(current, pending, bundle, now)
	if err != nil {
		return chain.Signed{}, k.refused(current, bundle, err)
	}
	if err := k.Store.Append(signed); err != nil {
		return chain.Signed{}, fmt.Errorf("storing the cancelling policy: %w", err)
	}
	for _, removal := range pending {
		if err := k.Store.MarkCancelled(removal, signed.Digest, now); err != nil {
			return chain.Signed{}, err
		}
	}
	return signed, k.Audit.Record(chain.AuditRecord{
		At: now, Event: EventRemovalCancelled, KeyID: signed.Signers[0], Person: pending[0].Remover,
		Digest: signed.Digest,
	})
}

// Settle ends every removal whose pause is over: it audits the end once and marks the removal. The key stays removed;
// nothing else changes. The server calls it on its own clock.
func (k *Keeper) Settle() error {
	now := k.Clock()
	states, err := k.Store.Removals()
	if err != nil {
		return err
	}
	for _, state := range states {
		if state.Cancelled || state.Settled || state.Pending(now) {
			continue
		}
		if err := k.Store.MarkSettled(state.Removal, now); err != nil {
			return err
		}
		for _, key := range state.Keys {
			if err := k.Audit.Record(chain.AuditRecord{
				At: now, Event: EventRemovalFinal, KeyID: key.KeyID, Person: key.Person, Digest: state.Digest,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// pause starts the removal an accepted policy made, if it made one: it records it and writes a notice, an audit
// record, for every key holder of the policy it replaced.
func (k *Keeper) pause(current Current, signed chain.Signed) error {
	var next contract.TrustPolicy
	if err := jsonPolicy(signed.Payload, &next); err != nil {
		return err
	}
	now := k.Clock()
	removal, ok := removalOf(current, signed, next, now)
	if !ok {
		return nil
	}
	if err := k.Store.RecordRemoval(removal); err != nil {
		return err
	}
	for _, key := range current.Policy.Keys {
		if err := k.Audit.Record(chain.AuditRecord{
			At: now, Event: EventRemovalPending, KeyID: string(key.KeyID), Person: string(key.Person),
			Digest: signed.Digest,
		}); err != nil {
			return err
		}
	}
	return nil
}

// forgetRestored drops from the removed list every key the policy in force lists again: a cancelled removal gives
// its keys back, and no other policy can list a removed key.
func forgetRestored(current Current) Current {
	listed := keyIDsOf(current.Policy)
	current.Removed = slices.DeleteFunc(slices.Clone(current.Removed), func(id string) bool {
		return slices.Contains(listed, id)
	})
	return current
}

func keyIDsOf(policy contract.TrustPolicy) []string {
	ids := make([]string, 0, len(policy.Keys))
	for _, key := range policy.Keys {
		ids = append(ids, string(key.KeyID))
	}
	return ids
}
