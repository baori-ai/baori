import { Agent, tool, type AgentFlow } from 'baori'

import { SaveNote } from '../../approvals/SaveNote.js'
import { SendFollowUp } from '../../approvals/SendFollowUp.js'
import { FollowUpResult, Lead } from '../../schemas/Lead.js'
import { DraftFollowUp } from '../../steps/DraftFollowUp.js'

interface Contact {
  readonly id: string
  readonly properties: { readonly email?: string; readonly firstname?: string }
}

/** The contact a lead names: its id, the first contact event's id, or its email. */
function lookup(lead: Lead): { contactId: string; idProperty?: 'email' } | undefined {
  const id = lead.contactId ?? lead.events?.[0]?.objectId.toString()
  if (id !== undefined) return { contactId: id }
  return lead.email === undefined ? undefined : { contactId: lead.email, idProperty: 'email' }
}

/** When the lead came in: its received time, the event's time, or when this run sent the mail. */
function receivedAt(lead: Lead, sentAt: string): string {
  const occurred = lead.events?.[0]?.occurredAt
  return lead.receivedAt ?? (occurred === undefined ? sentAt : new Date(occurred).toISOString())
}

/** The email of the contact found, or nothing when the contact has none. */
const emailOf = (contact: unknown): string => (contact as Contact).properties.email ?? ''

/** Whether the contact lookup found one: a lookup that failed leaves no value, sent as null. */
const known = (contact: unknown): boolean => contact !== undefined && contact !== null

/** Why a run stops before anything is drafted. */
const noLead =
  'This lead has no email and no contact id, so there is nobody to follow up. Nothing was drafted.'
const noContact =
  'No HubSpot contact matches this lead, so no follow-up was drafted and no approval asked.'
const noEmail =
  'This HubSpot contact has no email, so there is nowhere to send a follow-up. Nothing was drafted or sent.'

export default class FollowUp extends Agent {
  readonly title = 'Follow up a new lead, with a person approving the mail and the note'
  readonly input = Lead
  readonly output = FollowUpResult

  flow(): AgentFlow {
    return this.step(tool('hubspot/get-contact'))
      .as('contact')
      .with((c) => lookup(c.input) ?? {})
      .when('the lead names an email or a contact', (c) => lookup(c.input) !== undefined)
      .optional()
      .stopUnless('the lead names an email or a contact', (c) => lookup(c.input) !== undefined)
      .orStop(noLead)
      .stopUnless('the lead is a HubSpot contact', (c) => known(c.contact))
      .orStop(noContact)
      .stopUnless('the contact has an email', (c) => emailOf(c.contact) !== '')
      .orStop(noEmail)
      .step(DraftFollowUp)
      .with((c) => ({
        name: (c.contact as Contact).properties.firstname ?? c.input.name ?? 'there',
        message: c.input.message ?? 'a question about our work',
      }))
      .approval(SendFollowUp)
      .step(tool('mail/send-mail'))
      .as('sent')
      .with((c) => ({ to: [emailOf(c.contact)], subject: c.draft.subject, body: c.draft.text }))
      .approval(SaveNote)
      .step(tool('hubspot/create-note'))
      .as('note')
      .with((c) => ({
        properties: {
          hs_note_body: `Follow-up sent: ${c.draft.text}`,
          hs_timestamp: receivedAt(c.input, (c.sent as { sentAt: string }).sentAt),
        },
        associations: [{ to: { id: (c.contact as Contact).id } }],
      }))
      .output((c) => ({
        contactId: (c.contact as Contact).id,
        sentTo: emailOf(c.contact),
        noteId: (c.note as { id: string }).id,
      }))
  }
}
