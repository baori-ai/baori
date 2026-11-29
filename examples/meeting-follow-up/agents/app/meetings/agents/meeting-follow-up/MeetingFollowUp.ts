import { Agent, tool, type AgentFlow } from 'baori'

import { BookMeeting } from '../../approvals/BookMeeting.js'
import { SendFollowUp } from '../../approvals/SendFollowUp.js'
import { FollowUpResult, Meeting } from '../../schemas/Meeting.js'
import { weekAfter } from '../../slots/free-slot.js'
import { DraftFollowUp } from '../../steps/DraftFollowUp.js'
import { PickSlot } from '../../steps/PickSlot.js'

interface Recipient {
  readonly emailAddress: { readonly address: string }
}

const noSlot =
  'The week after the meeting has no free hour from Monday to Friday, 09:00 to 17:00, so no follow-up was drafted and no approval asked.'
const stranger =
  'The draft is addressed to someone who did not attend the meeting, so no approval was asked and nothing was sent. Address it to the attendees only.'

const list = (value: unknown): readonly unknown[] => (Array.isArray(value) ? value : [])

/** The addresses of a send's recipients, or none when the value is not a list. */
const addressesOf = (recipients: unknown): string[] =>
  list(recipients).map((one) => (one as Recipient).emailAddress.address)

/** Whether the send has a recipient and every one of them attended, ignoring case. */
function onlyAttendees(recipients: unknown, attendees: unknown): boolean {
  const known = list(attendees).map((one) => String(one).toLowerCase())
  const sent = addressesOf(recipients)
  if (!Array.isArray(recipients)) return true
  return sent.length > 0 && sent.every((address) => known.includes(address.toLowerCase()))
}

/** The attendees as the invitation takes them. */
const inviteesOf = (attendees: unknown): Recipient[] =>
  list(attendees).map((address) => ({ emailAddress: { address: String(address) } }))

export default class MeetingFollowUp extends Agent {
  readonly title = 'Follow up a meeting, with a person approving the email and the next meeting'
  readonly input = Meeting
  readonly output = FollowUpResult

  flow(): AgentFlow {
    return this.step(tool('outlook/list-events'))
      .as('events')
      .with((c) => weekAfter(c.input.heldOn))
      .step(PickSlot)
      .with((c) => ({ events: c.events, heldOn: c.input.heldOn }))
      .stopUnless('the week after the meeting has a free hour', (c) => c.slot.found)
      .orStop(noSlot)
      .step(DraftFollowUp)
      .with((c) => ({ notes: c.input.notes, attendees: c.input.attendees }))
      .stopUnless('the draft is for attendees only', (c) =>
        onlyAttendees(c.draft.message.toRecipients, c.input.attendees),
      )
      .orStop(stranger)
      .approval(SendFollowUp)
      .step(tool('outlook/send-message'))
      .as('sent')
      .with((c) => ({ message: c.sendFollowUp.message }))
      .approval(BookMeeting)
      .step(tool('outlook/create-event'))
      .as('event')
      .with((c) => ({
        subject: c.bookMeeting.subject,
        start: c.bookMeeting.start,
        end: c.bookMeeting.end,
        attendees: inviteesOf(c.input.attendees),
      }))
      .output((c) => ({
        sentTo: addressesOf(c.sendFollowUp.message.toRecipients),
        eventId: (c.event as { id: string }).id,
        start: c.bookMeeting.start.dateTime,
      }))
  }
}
