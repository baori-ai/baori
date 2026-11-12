import { z } from 'zod'

export const Window = z.object({
  days: z.number().refine((n) => n > 0).optional().meta({ description: 'days back' }),
  label: z.string().meta({ description: 'shown to staff' }),
})
