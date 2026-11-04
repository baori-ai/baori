import { z } from 'zod'

/** The fraud check's answer. */
export const Verdict = z.object({
  ok: z.boolean().describe('it looks clean'),
  score: z.number(),
  reason: z.string(),
})

export type Verdict = z.infer<typeof Verdict>
