import { z } from 'zod'

/** A support ticket; the body is personal data, and its ids are trusted while its text is not (ruling A). */
export const Ticket = z.object({
  id: z.string().meta({ trusted: true }),
  subject: z.string(),
  body: z.string().meta({ dataClass: 'personal' }),
  orderId: z.string().meta({ trusted: true }),
  customerId: z.string().meta({ trusted: true }),
})
