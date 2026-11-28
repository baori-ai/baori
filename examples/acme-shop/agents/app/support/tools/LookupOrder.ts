import { z } from 'zod'

import { Tool, type In } from 'baori'

import { Order } from '../../schemas/Order.js'
import type { Shop } from '../../fakes/shop.js'

export class LookupOrder extends Tool {
  static readonly connection = 'shop'
  readonly key = 'order'
  readonly title = 'Look up the order'
  readonly input = z.strictObject({ orderId: z.string() })
  readonly output = Order

  run({ orderId }: In<this>): Promise<Order | undefined> {
    return this.connection<Shop>('shop').order(orderId)
  }
}
