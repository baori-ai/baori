import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class FindOrder extends Tool {
  static override readonly connection = 'shop'
  override readonly key = 'order'
  override readonly input = z.strictObject({ orderId: z.string() })
  override readonly output = z.object({ id: z.string(), total: z.number() })
}
