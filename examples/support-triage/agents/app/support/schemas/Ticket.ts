import { z } from 'zod'

/** A Zendesk ticket as it reaches the desk: its ids are trusted, its text is personal and not trusted. */
export const Ticket = z.object({
  id: z.string().meta({ trusted: true }),
  subject: z.string(),
  body: z.string().meta({ dataClass: 'personal' }),
  orderId: z.string().meta({ trusted: true }),
  customerId: z.string().meta({ trusted: true }),
})
