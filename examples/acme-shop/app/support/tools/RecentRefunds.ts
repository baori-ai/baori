import { z } from 'zod'

import { Tool, type In } from 'baori'

import { shop } from '../../fakes/shop.js'

export class RecentRefunds extends Tool {
  readonly key = 'history'
  readonly title = 'Count recent refunds'
  readonly input = z.object({ customerId: z.string() })
  readonly output = z.object({ count: z.number(), total: z.number() })

  run({ customerId }: In<this>): { count: number; total: number } {
    return shop.recentRefunds(customerId)
  }
}
