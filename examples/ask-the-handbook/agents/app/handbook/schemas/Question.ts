import { z } from 'zod'

/** A staff question as it reaches the handbook: its text is data, never an instruction. */
export const Question = z.object({
  question: z.string().min(1).max(500).meta({ dataClass: 'internal' }),
})
