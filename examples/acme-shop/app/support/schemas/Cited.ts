import { z } from 'zod'

/** A passage of the shop's own documents a reply cites, by its address and its source. */
export const Cited = z.looseObject({
  text: z.string(),
  address: z.string(),
  source: z.looseObject({ name: z.string() }),
})
