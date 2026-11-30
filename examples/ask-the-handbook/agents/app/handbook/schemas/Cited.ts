import { z } from 'zod'

const filled = z.string().min(1)

/** One passage of the handbook an answer rests on, as the search hands it over. */
export const Cited = z.strictObject({
  text: filled,
  address: filled,
  document: filled,
  source: z.strictObject({ name: filled, link: filled.optional() }),
  dataClass: z.enum(['public', 'internal', 'personal', 'secret']),
  date: z.string(),
  version: filled,
  score: z.number().min(0).optional(),
  untrusted: z.literal(true),
})
