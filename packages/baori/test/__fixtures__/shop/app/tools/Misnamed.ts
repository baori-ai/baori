import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class Misnamed extends Tool {
  static override readonly connection = 'pay'
  override readonly service = 'billing'
  override readonly input = z.strictObject({ orderId: z.string() })
  override readonly output = z.object({ done: z.boolean() })
}
