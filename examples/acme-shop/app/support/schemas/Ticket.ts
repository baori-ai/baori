import { z } from 'zod'

/** A support ticket; the body is personal data. */
export const Ticket = z.object({
  id: z.string(),
  subject: z.string(),
  body: z.string().meta({ dataClass: 'personal' }),
  orderId: z.string(),
  customerId: z.string(),
})
