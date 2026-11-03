import { z } from 'zod'

/** What the refund agent gives back. */
export const RefundResult = z.object({
  refunded: z.boolean(),
  amount: z.number(),
  reply: z.string(),
})
