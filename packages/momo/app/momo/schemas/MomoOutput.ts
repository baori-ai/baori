import { z } from 'zod'

export const MomoOutput = z.strictObject({
  week: z.string(),
  proposed: z.number(),
  reported: z.boolean(),
})
export type MomoOutput = z.infer<typeof MomoOutput>
