import { z } from 'zod'

export const ShipOutput = z.object({
  carrier: z.enum(['post', 'courier']),
  note: z.string().optional(),
})
