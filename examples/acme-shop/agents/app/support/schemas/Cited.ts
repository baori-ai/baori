import { z } from 'zod'

/** A passage of the shop's own documents a reply cites, by its address and its source, in the shape a search gives it. */
export const Cited = z.strictObject({
  text: z.string().min(1),
  address: z.string().min(1),
  document: z.string().min(1),
  source: z.strictObject({ name: z.string().min(1), link: z.string().min(1).optional() }),
  dataClass: z.enum(['public', 'internal', 'personal', 'secret']),
  date: z.string(),
  version: z.string().min(1),
  score: z.number().min(0).optional(),
  untrusted: z.literal(true),
})
