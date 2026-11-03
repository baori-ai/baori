import { z } from 'zod'

import { Agent } from '../../../src/index.js'

/** The fixture agents' input and output. */
export class Base extends Agent {
  override readonly input = z.object({
    orderId: z.string(),
    personId: z.string(),
    note: z.string(),
  })
  override readonly output = z.object({ total: z.number() })
}
