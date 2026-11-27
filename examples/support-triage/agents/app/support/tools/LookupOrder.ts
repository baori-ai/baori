import { z } from 'zod'

import { Tool, type In } from 'baori'

import type { Shop } from '../../fakes/shop.js'
import { Order } from '../../schemas/Order.js'

/** Reads the order a ticket names from the shop's order book. */
export class LookupOrder extends Tool {
  readonly title = 'Look up the order'
  readonly key = 'order'
  static readonly connection = 'shop'
  readonly output = Order
  readonly input = z.strictObject({ orderId: z.string() })

  run(asked: In<this>): Promise<Order | undefined> {
    return this.connection<Shop>('shop').order(asked.orderId)
  }
}
