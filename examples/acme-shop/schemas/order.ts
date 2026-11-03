import { z } from 'zod'

/** An order of the shop. */
export const Order = z.object({
  id: z.string(),
  total: z.number(),
  currency: z.string(),
  status: z.enum(['placed', 'shipped', 'delivered', 'returned']),
})

export type Order = z.infer<typeof Order>
