import { z } from 'zod'

import { CodeStep } from 'baori'

import { shop } from '../../fakes/shop.js'

export class CountRefunds extends CodeStep {
  readonly key = 'returned'
  readonly title = 'Count the returned orders'
  readonly output = z.object({ count: z.number() })

  async run(): Promise<{ count: number }> {
    const ids = ['A-1001', 'A-1002', 'A-1003', 'A-1004', 'A-1005']
    const orders = await Promise.all(ids.map((id) => shop.order(id)))
    return { count: orders.filter((order) => order?.status === 'returned').length }
  }
}
