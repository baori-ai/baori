import { Agent, tool, type AgentFlow } from 'baori'

import { SaveNote } from '../../approvals/SaveNote.js'
import { SendFollowUp } from '../../approvals/SendFollowUp.js'
import { FollowUpResult, Lead } from '../../schemas/Lead.js'
import { DraftFollowUp } from '../../steps/DraftFollowUp.js'
import { SendFollowUpMail } from '../../tools/SendFollowUp.js'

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

/** When the lead came in: its received time, the event's time, or the start of the run's day. */
function receivedAt(lead: Lead): string {
  const occurred = lead.events?.[0]?.occurredAt
  return lead.receivedAt ?? new Date(occurred ?? 0).toISOString()
}

/** Whether the contact lookup found one: a lookup that failed leaves no value, sent as null. */
const known = (contact: unknown): boolean => contact !== undefined && contact !== null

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
      .orStop(
        'This lead has no email and no contact id, so there is nobody to follow up. Nothing was drafted.',
      )
      .stopUnless('the lead is a HubSpot contact', (c) => known(c.contact))
      .orStop(
        'No HubSpot contact matches this lead, so no follow-up was drafted and no approval asked.',
      )
      .step(DraftFollowUp)
      .with((c) => ({
        name: (c.contact as Contact).properties.firstname ?? c.input.name ?? 'there',
        message: c.input.message ?? 'a question about our work',
      }))
      .approval(SendFollowUp)
      .step(SendFollowUpMail)
      .with((c) => ({ to: (c.contact as Contact).properties.email ?? '', text: c.draft.text }))
      .approval(SaveNote)
      .step(tool('hubspot/create-note'))
      .as('note')
      .with((c) => ({
        properties: {
          hs_note_body: `Follow-up sent: ${c.draft.text}`,
          hs_timestamp: receivedAt(c.input),
        },
        associations: [{ to: { id: (c.contact as Contact).id } }],
      }))
      .output((c) => ({
        contactId: (c.contact as Contact).id,
        sentTo: (c.contact as Contact).properties.email ?? '',
        noteId: (c.note as { id: string }).id,
      }))
  }
}
