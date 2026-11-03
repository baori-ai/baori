import { z } from 'zod'

import { Tool, type In } from 'baori'

import { Order } from '../schemas/order.js'
import { shop } from '../systems/shop.js'

export class LookupOrder extends Tool {
  override readonly key = 'order'
  override readonly title = 'Look up the order'
  override readonly input = z.object({ id: z.string() })
  override readonly output = Order

  override run({ id }: In<this>): Order | undefined {
    return shop.order(id)
  }
}
