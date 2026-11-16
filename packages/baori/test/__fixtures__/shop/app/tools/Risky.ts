import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class Risky extends Tool {
  static override readonly connection = 'pay'
  override readonly risk = 'low'
  override readonly input = z.strictObject({ orderId: z.string() })
  override readonly output = z.object({ total: z.number() })
}
