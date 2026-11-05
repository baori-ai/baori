import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class FarAway extends Tool {
  override readonly input = z.object({ orderId: z.string() })
  override readonly output = z.object({ done: z.boolean() })
}
