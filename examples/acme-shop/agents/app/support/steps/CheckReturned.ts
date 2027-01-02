import { z } from 'zod'

import { CodeStep } from 'baori'

import { shop } from '../../fakes/shop.js'
import { ListedOrder } from './ListOrders.js'

export class CheckReturned extends CodeStep {
  readonly key = 'returned'
  readonly title = 'Say whether this order came back'
  readonly input = ListedOrder
  readonly output = z.object({ returned: z.boolean() })

  async run({ id }: ListedOrder): Promise<{ returned: boolean }> {
    const order = await shop.order(id)
    return { returned: order?.status === 'returned' }
  }
}
