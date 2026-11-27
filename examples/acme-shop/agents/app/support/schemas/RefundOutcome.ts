import { z } from 'zod'

/** What a refund write gives back. */
export const RefundOutcome = z.object({
  ok: z.boolean(),
  amount: z.number(),
  reference: z.string(),
})

/** What a refund write needs. */
export const RefundRequest = z.object({ orderId: z.string(), amount: z.number() })

export type RefundOutcome = z.infer<typeof RefundOutcome>
