package channels

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The reasons of a refused answer, as approval.answer_refused names them.
const (
	ReasonUnmapped   = answering.Unmapped
	ReasonIneligible = answering.Ineligible
	ReasonStarter    = answering.Starter
	ReasonAnswered   = answering.Answered
	ReasonLate       = answering.Late
	ReasonReplaced   = answering.Replaced
	ReasonHighRisk   = answering.HighRisk
	ReasonChange     = answering.Change
	ReasonTenant     = answering.Tenant
)

// replyFor is the polite sentence each refusal shows the person who pressed, and only them. None says who may answer
// or names an internal id.
func replyFor(reason string) string {
	switch reason {
	case ReasonUnmapped:
		return "You are not set up to answer approvals here, so nothing was recorded. Ask the owner of this app to add you."
	case ReasonIneligible:
		return "This approval needs someone in another role, so your answer was not recorded."
	case ReasonStarter:
		return "You started this run, so someone else needs to approve it. Your answer was not recorded."
	case ReasonLate:
		return "The time to answer this approval ran out, so your answer was not recorded."
	case ReasonReplaced:
		return "This card was replaced after a value changed. Answer on the new card."
	case ReasonHighRisk:
		return "A high-risk approval must be answered in the console after you sign in again, not here."
	case ReasonChange:
		return "That change cannot be made: only the listed fields, each within what was proposed."
	case ReasonTenant:
		return "This card belongs to another organisation's Teams, so your answer was not recorded."
	default:
		return "This approval already has its answer, so yours was not recorded."
	}
}

// Engine is what the desk asks of the engine: the one answer path, and the record of a refused attempt.
type Engine interface {
	AnswerVerified(approvalID string, verified engine.Verified) (store.Approval, error)
	RefuseAnswer(approvalID string, refusal engine.Refusal) error
}

// People maps a channel's user id to an approver identity, by exact id only.
type People interface {
	Lookup(connection, user string) (approvers.Identity, bool, error)
}

// Desk answers presses that the signing package has already verified.
type Desk struct {
	service *Service
	engine  Engine
	people  People
}

// Desk returns the answers desk of the service.
func (s *Service) Desk(e Engine, people People) *Desk {
	return &Desk{service: s, engine: e, people: people}
}

// Answer reads a verified body and answers it inside the channel's deadline. A press whose reply address is outside
// its connection's hosts is refused with no call. A channel that waits on the press for its answer gets it at once;
// any other is acknowledged first, with the engine's answer and the card's update following it.
func (d *Desk) Answer(w http.ResponseWriter, connection string, body []byte) {
	driver, known := d.service.options.Drivers[connection]
	if !known {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	press, err := driver.Pressed(body)
	if errors.Is(err, ErrOutside) {
		d.service.options.Logger.Warn("a press naming a reply address outside its connection's hosts was refused",
			slog.String("connection", connection), slog.Time("at", d.service.options.Clock.Now()))
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if err != nil || press.Kind == PressClosed {
		w.WriteHeader(http.StatusOK)
		return
	}
	if invoker, waits := driver.(Invoker); waits {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(d.invoked(invoker, driver, press, connection))
		return
	}
	d.answerLater(w, driver, press, connection)
}

// answerLater acknowledges a press at once. A change press opens the modal first, before any engine call; a submitted
// change is checked against exactly the fields a person may change.
func (d *Desk) answerLater(w http.ResponseWriter, driver Driver, press Press, connection string) {
	if press.Kind == PressChange {
		d.openChange(driver, press)
		w.WriteHeader(http.StatusOK)
		return
	}
	change, problems := d.checkSubmit(press)
	if len(problems) > 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(driver.FieldErrors(problems))
		d.service.owner.Go(func() {
			shown := press
			shown.Ref = d.refOf(press.Approval, connection)
			d.service.tell(driver, shown, d.refuse(shown, refused{reason: ReasonChange}, connection))
		})
		return
	}
	w.WriteHeader(http.StatusOK)
	d.service.owner.Go(func() { d.settle(driver, press, change, connection) })
}

func (d *Desk) openChange(driver Driver, press Press) {
	approval, err := d.service.options.Store.Approval(press.Approval)
	if err != nil || approval.Status != store.ApprovalPending {
		d.service.owner.Go(func() { d.service.tell(driver, press, replyFor(ReasonAnswered)) })
		return
	}
	card := Compose(engine.ChannelNote{Approval: approval}, d.service.options.Console)
	_, err = d.service.call(func(ctx context.Context) (string, error) {
		return "", driver.OpenChange(ctx, press.Trigger, card)
	})
	if err != nil {
		reason, _, _ := reasonOf(err)
		d.service.options.Logger.Warn("the change form could not open", slog.String("runId", approval.RunID),
			slog.String("approvalId", approval.ID), slog.String("reason", reason))
	}
}

type refused struct {
	reason   string
	identity string
}

// settle answers a press and shows the presser the reply of a refusal, if any.
func (d *Desk) settle(driver Driver, given Press, change map[string]any, connection string) {
	press := given
	if press.Ref == "" {
		press.Ref = d.refOf(press.Approval, connection)
	}
	if said := d.decide(press, change, connection); said != "" {
		d.service.tell(driver, press, said)
	}
}

// decide answers through the engine as the mapped identity, or refuses: a press from another organisation, an
// unmapped user, and every refusal the engine gives. It gives the reply the presser sees, none for a taken answer. A
// second press by the person who already answered is a repeat, so it records nothing.
func (d *Desk) decide(press Press, change map[string]any, connection string) string {
	if press.Foreign {
		return d.refuse(press, refused{reason: ReasonTenant}, connection)
	}
	who, found, err := d.people.Lookup(connection, press.User)
	if err != nil {
		d.service.options.Logger.Error("the approvers file could not be read", slog.String("approvalId", press.Approval),
			slog.Any("error", err))
	}
	if !found {
		return d.refuse(press, refused{reason: ReasonUnmapped}, connection)
	}
	answer := store.Answer{Decision: decisionOf(press), Revision: press.Revision, Via: connection, Change: change}
	_, err = d.engine.AnswerVerified(press.Approval, engine.Verified{Answer: answer, Identity: who})
	if err == nil {
		return ""
	}
	reason := engine.ReasonOf(err)
	if reason == ReasonAnswered && d.answeredBy(press.Approval, who.Name) {
		return replyFor(ReasonAnswered)
	}
	return d.refuse(press, refused{reason: reason, identity: who.Name}, connection)
}

func (d *Desk) answeredBy(approvalID, name string) bool {
	approval, err := d.service.options.Store.Approval(approvalID)
	return err == nil && slices.ContainsFunc(approval.Answers, func(a store.Answer) bool { return a.By == name })
}

// refuse records a refused press and gives the reply that names why.
func (d *Desk) refuse(press Press, why refused, connection string) string {
	err := d.engine.RefuseAnswer(press.Approval, engine.Refusal{
		Via: connection, Reason: why.reason, User: press.User, Identity: why.identity,
	})
	if err != nil {
		d.service.options.Logger.Error("a refused answer could not be recorded", slog.String("approvalId", press.Approval),
			slog.String("reason", why.reason), slog.Any("error", err))
	}
	return replyFor(why.reason)
}

func decisionOf(press Press) string {
	if press.Kind == PressRefuse {
		return store.ApprovalDeclined
	}
	return store.ApprovalApproved
}
