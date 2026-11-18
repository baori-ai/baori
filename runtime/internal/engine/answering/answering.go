// Package answering holds what the engine's one answer check says about an answer: why it was refused, under which
// channel, and the value approval.answered carries.
package answering

import (
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The reasons of a refused answer, as approval.answer_refused names them.
const (
	Unmapped   = "unmapped"
	Ineligible = "ineligible"
	Starter    = "starter"
	Answered   = "answered"
	Late       = "late"
	Replaced   = "replaced"
	HighRisk   = "high-risk"
	Change     = "change-refused"
	Tenant     = "other-tenant"
)

// ViaConsole is the channel a refused answer from POST /api/approvals/{id} is recorded under when it names none.
const ViaConsole = "console"

// ErrHighRisk refuses an answer from a channel to an approval of a high-risk agent: that approval is answered on the
// console run page only, whatever a channel shows or sends.
var ErrHighRisk = errors.New("a high-risk approval is answered in the console only")

// Known pairs an error with the reason it is refused under.
type Known struct {
	Err    error
	Reason string
}

// knownErrs gives the pairs every answer path shares.
func knownErrs() []Known {
	return []Known{
		{ErrHighRisk, HighRisk},
		{ErrReconfirm, Reconfirm},
		{approvers.ErrIneligible, Ineligible},
		{approvers.ErrStarter, Starter},
		{store.ErrApprovalExpired, Late},
		{store.ErrStaleRevision, Replaced},
		{store.ErrNotChangeable, Change},
		{store.ErrRaised, Change},
		{store.ErrNoSuchSlot, Ineligible},
	}
}

// ReasonOf names the refusal of an answer's error, trying more first; anything neither knows reads as already
// answered, the refusal that changes nothing.
func ReasonOf(err error, more ...Known) string {
	for _, pair := range append(more, knownErrs()...) {
		if errors.Is(err, pair.Err) {
			return pair.Reason
		}
	}
	return Answered
}

// Via is the channel an answer names, or the console when it names none.
func Via(answer store.Answer) string {
	if answer.Via == "" {
		return ViaConsole
	}
	return answer.Via
}

// Value is what approval.answered carries for the approval's last answer.
func Value(approval store.Approval) map[string]any {
	last := approval.Answers[len(approval.Answers)-1]
	value := map[string]any{
		"approvalId": approval.ID, "decision": last.Decision, "by": last.By,
		"received": len(approval.Answers), "needed": approval.Count,
	}
	for name, text := range map[string]string{"via": last.Via, "comment": last.Comment} {
		if text != "" {
			value[name] = text
		}
	}
	if len(last.Change) > 0 {
		value["change"] = last.Change
	}
	if last.Person != "" {
		value["person"], value["signedInAt"] = last.Person, last.SignedInAt.UnixMilli()
		value["answeredAt"] = last.At.UnixMilli()
	}
	return value
}

// Directory finds the person a typed name names.
type Directory interface {
	Person(name string) (approvers.Identity, bool, error)
}

// Who is the person a console answer's typed name names in the directory, or that name alone when the directory is nil
// or names nobody by it.
func Who(directory Directory, name string) (approvers.Identity, error) {
	if directory == nil {
		return approvers.Identity{Name: name}, nil
	}
	found, ok, err := directory.Person(name)
	if err != nil || !ok {
		return approvers.Identity{Name: name}, err
	}
	return found, nil
}

// Refusal is an answer from a channel the guard refused: the connection, why, the channel's user id and the identity
// it maps to, when it maps.
type Refusal struct {
	Via      string
	Reason   string
	User     string
	Identity string
}

// Value is what approval.answer_refused carries for the refusal at the approval's step.
func (refusal Refusal) Value(approvalID string, step any) map[string]any {
	value := map[string]any{
		"approvalId": approvalID, "step": step, "via": refusal.Via, "reason": refusal.Reason, "channelUser": refusal.User,
	}
	if refusal.Identity != "" {
		value["identity"] = refusal.Identity
	}
	return value
}

// Verified is an answer whose person a channel's signed payload and the owner's mapping vouch for. SignedIn, when
// set, is the console sign-in it came through, with the person's issuer, subject and auth time, and Window how long
// that issuer's sign-in vouches for a high-risk answer; zero is the default.
type Verified struct {
	Answer   store.Answer
	Identity approvers.Identity
	SignedIn *callers.Person
	Window   time.Duration
}

// Due says whether the approval's deadline, when it has one, has come by now.
func Due(approval store.Approval, now time.Time) bool {
	return !approval.ExpiresAt.IsZero() && !now.Before(approval.ExpiresAt)
}
