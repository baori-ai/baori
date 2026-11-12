import { z } from 'zod'

export const Reason = z
  .string()
  .meta({ description: 'why the refund was asked' })
  .refine((text) => text.length > 3)
