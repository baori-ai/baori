import { z } from 'zod'

const email = z
  .string()
  .max(254)
  .regex(/^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/u)

/** A meeting that was held: its notes, who attended and the day it was held. */
export const Meeting = z.object({
  notes: z.string().max(10000),
  attendees: z.array(email).max(50),
  heldOn: z.string().regex(/^\d{4}-\d{2}-\d{2}$/u),
})

export type Meeting = z.infer<typeof Meeting>

/** What the run ends with: who the follow-up went to and the meeting booked. */
export const FollowUpResult = z.object({
  sentTo: z.array(z.string()),
  eventId: z.string(),
  start: z.string(),
})

const recipient = z.object({ emailAddress: z.object({ address: z.string() }) })

/** The drafted follow-up in the shape the send takes, and a subject for the next meeting. */
export const Draft = z.object({
  message: z.object({
    subject: z.string(),
    body: z.object({ contentType: z.literal('Text'), content: z.string() }),
    toRecipients: z.array(recipient),
  }),
  meeting: z.string(),
})

export type Draft = z.infer<typeof Draft>
