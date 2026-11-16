import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class FarAway extends Tool {
  static override readonly connection = 'far'
  override readonly input = z.strictObject({ orderId: z.string() })
  override readonly output = z.object({ done: z.boolean() })
}
