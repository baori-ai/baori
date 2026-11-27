import { z } from 'zod'

/** An order a customer writes about, as the shop's order book holds it. */
export const Order = z.object({
  id: z.string(),
  status: z.enum(['placed', 'shipped', 'delivered', 'returned']),
  total: z.number(),
  currency: z.string(),
})

export type Order = z.infer<typeof Order>
