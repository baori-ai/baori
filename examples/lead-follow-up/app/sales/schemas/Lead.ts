import { z } from 'zod'

/**
 * The HubSpot contact.creation event a signed delivery starts this run for: the contact it names.
 * Open on purpose (looseObject): HubSpot adds fields to its events, and only these two are read.
 */
const ContactEvent = z.looseObject({
  objectId: z.number().int(),
  occurredAt: z.number().int().optional(),
})

/** A new lead: handed in from a form in Play, or one contact.creation event of a signed HubSpot delivery live. */
export const Lead = z.object({
  name: z.string().max(200).optional(),
  email: z.string().max(254).optional(),
  message: z.string().max(5000).optional(),
  receivedAt: z.string().optional(),
  contactId: z
    .string()
    .regex(/^[0-9]{1,20}$/u)
    .optional(),
  event: ContactEvent.optional(),
  occurredAt: z.string().optional(),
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
