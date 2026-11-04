import { z } from 'zod'

import { Tool, type In } from 'baori'

import { Order } from '../schemas/order.js'
import { shop } from '../systems/shop.js'

export class LookupOrder extends Tool {
  readonly key = 'order'
  readonly title = 'Look up the order'
  readonly input = z.object({ orderId: z.string() })
  readonly output = Order

  run({ orderId }: In<this>): Order | undefined {
    return shop.order(orderId)
  }
}
