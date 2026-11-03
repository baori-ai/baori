import { z } from 'zod'

import { Tool, type In } from 'baori'

import { shop } from '../systems/shop.js'

export class RecentRefunds extends Tool {
  override readonly key = 'history'
  override readonly title = 'Count recent refunds'
  override readonly input = z.object({ customerId: z.string() })
  override readonly output = z.object({ count: z.number(), total: z.number() })

  override run({ customerId }: In<this>): { count: number; total: number } {
    return shop.recentRefunds(customerId)
  }
}
