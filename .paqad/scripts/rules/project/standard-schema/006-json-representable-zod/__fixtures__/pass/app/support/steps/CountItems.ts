import { z } from 'zod'

export const CountItemsInput = z.object({
  orderId: z.string(),
  placedAt: z.string().meta({ description: 'ISO date of the order' }),
  tags: z.array(z.string()),
})
