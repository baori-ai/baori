package channels

import (
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// recorded is the reply to a press whose answer was taken; the card's update follows it.
const recorded = "Your answer was recorded. The card shows it in a moment."

// invoked answers a press of a channel that waits for its answer, through the same checks as every other channel: a
// press from another tenant is refused first, whatever it holds; a change press gets the change form while the
// approval waits, a submitted change is checked against exactly the fields a person may change, and any other press
// is answered by the engine. The presser alone sees what it gives.
func (d *Desk) invoked(invoker Invoker, driver Driver, given Press, connection string) []byte {
	press := given
	if press.Ref == "" {
		press.Ref = d.refOf(press.Approval, connection)
	}
	if press.Foreign {
		return invoker.Said(press, d.refuse(press, refused{reason: ReasonTenant}, connection))
	}
	if press.Kind == PressChange {
		return d.formOf(invoker, press)
	}
	change, problems := d.checkSubmit(press)
	if len(problems) > 0 {
		d.refuse(press, refused{reason: ReasonChange}, connection)
		return driver.FieldErrors(problems)
	}
	if said := d.decide(press, change, connection); said != "" {
		return invoker.Said(press, said)
	}
	return invoker.Said(press, recorded)
}

// formOf is the change form of a waiting approval, holding only the fields a person may change, or the reply that it
// already has its answer or that its time ran out.
func (d *Desk) formOf(invoker Invoker, press Press) []byte {
	approval, err := d.service.options.Store.Approval(press.Approval)
	ranOut := approval.Status == store.ApprovalPending && d.pastDeadline(approval)
	if err == nil && (approval.Status == store.ApprovalExpired || ranOut) {
		return invoker.Said(press, replyFor(ReasonLate))
	}
	if err != nil || approval.Status != store.ApprovalPending {
		return invoker.Said(press, replyFor(ReasonAnswered))
	}
	return invoker.Form(Compose(engine.ChannelNote{Approval: approval}, d.service.options.Console))
}
