import { z } from 'zod'

import { Agent, step, type AgentFlow, type LoopCtx } from 'baori'

import { CheckReturned } from '../../steps/CheckReturned.js'
import { ListOrders, type ListedOrder } from '../../steps/ListOrders.js'

/** A loop: the same step runs for each order, so the picture shows every one and a cut-off run goes on with the rest. */
export default class NightlyReport extends Agent {
  readonly title = 'Report the returned orders'
  readonly input = z.strictObject({})
  readonly output = z.object({ returned: z.number() })

  flow(): AgentFlow {
    return this.step(ListOrders)
      .each(
        'checked',
        (c) => c.orders,
        () => [step(CheckReturned).with((c: LoopCtx<ListedOrder>) => c.item)],
      )
      .keyedBy('id')
      .output((c) => ({ returned: c.checked.filter(({ returned }) => returned).length }))
  }
}
