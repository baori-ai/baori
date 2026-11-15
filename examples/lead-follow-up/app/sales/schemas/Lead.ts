import { z } from 'zod'

/** One HubSpot contact event of a signed delivery: the contact it names and when it happened. */
const ContactEvent = z.looseObject({
  objectId: z.number().int(),
  occurredAt: z.number().int().optional(),
})

/** A new lead: handed in from a form in Play, or the contact events of a signed HubSpot delivery live. */
export const Lead = z.object({
  name: z.string().max(200).optional(),
  email: z.string().max(254).optional(),
  message: z.string().max(5000).optional(),
  receivedAt: z.string().optional(),
  contactId: z
    .string()
    .regex(/^[0-9]{1,20}$/u)
    .optional(),
  events: z.array(ContactEvent).optional(),
})

export type Lead = z.infer<typeof Lead>

/** What the run ends with: who the follow-up went to and the note saved on the contact. */
export const FollowUpResult = z.object({
  contactId: z.string(),
  sentTo: z.string(),
  noteId: z.string(),
})

/** The drafted follow-up mail. */
export const Draft = z.object({ subject: z.string(), text: z.string() })

/** What the mail send records, with the time of the send on the run's own clock. */
export const Sent = z.object({
  id: z.string(),
  to: z.string(),
  text: z.string(),
  sentAt: z.string(),
})

export type Sent = z.infer<typeof Sent>
