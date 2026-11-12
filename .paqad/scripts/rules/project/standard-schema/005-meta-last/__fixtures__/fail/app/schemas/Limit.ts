import { z } from 'zod'

export const Limit = z.object({
  max: z.number().meta({ description: 'largest refund' }).optional(),
})
