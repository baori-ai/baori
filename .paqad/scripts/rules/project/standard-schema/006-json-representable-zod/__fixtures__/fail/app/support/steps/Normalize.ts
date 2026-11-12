import { z } from 'zod'

export const NormalizeInput = z.object({
  email: z.string().transform((value) => value.toLowerCase()),
  total: z.number(),
})
