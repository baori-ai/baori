import { z } from 'zod'

import { CodeStep } from 'baori'

import { shop } from '../../fakes/shop.js'

export class CountRefunds extends CodeStep {
  readonly key = 'returned'
  readonly title = 'Count the returned orders'
  readonly output = z.object({ count: z.number() })

  run(): { count: number } {
    const ids = ['A-1001', 'A-1002', 'A-1003', 'A-1004', 'A-1005']
    return { count: ids.filter((id) => shop.order(id)?.status === 'returned').length }
  }
}
