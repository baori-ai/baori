import { z } from 'zod'

import { Tool, type In } from 'baori'

import type { Shop } from '../../fakes/shop.js'

export class RecentRefunds extends Tool {
  static readonly connection = 'shop'
  readonly key = 'history'
  readonly title = 'Count recent refunds'
  readonly input = z.strictObject({ customerId: z.string() })
  readonly output = z.object({ count: z.number(), total: z.number() })

  run({ customerId }: In<this>): Promise<{ count: number; total: number }> {
    return this.connection<Shop>('shop').recentRefunds(customerId)
  }
}
