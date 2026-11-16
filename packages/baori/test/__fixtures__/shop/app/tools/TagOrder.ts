import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class TagOrder extends Tool {
  static override readonly connection = 'shop'
  override readonly key = 'tag'
  override readonly input = z.object({ orderId: z.string(), tag: z.string().default('seen') })
  override readonly output = z.object({ tag: z.string().default('seen') })
}
