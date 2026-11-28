import { z } from 'zod'

import { Agent, type AgentFlow } from 'baori'

import { LookupOrder } from '../../tools/LookupOrder.js'

export default class OrderStatus extends Agent {
  readonly title = 'Tell where an order is'
  readonly input = z.strictObject({ orderId: z.string().meta({ trusted: true }) })
  readonly output = z.object({ status: z.string() })

  flow(): AgentFlow {
    return this.step(LookupOrder).output((c) => ({ status: c.order.status }))
  }
}
