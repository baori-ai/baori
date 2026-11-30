import { z } from 'zod'

/** What a question got: the answer and the document it came from. */
export const Answer = z.object({
  answer: z.string(),
  source: z.string(),
})

/** What the answer step writes: the answer in words, with the document named. */
export const Reply = z.object({ text: z.string(), source: z.string() })
