import { z } from 'zod'
import { Agent, Approval, type AgentFlow } from 'baori'

import { Pay, Plain } from '../../tools/shop.js'

class Asks extends Approval {
  override readonly key = 'asks'

  override show(c: { readonly input: { readonly total: number } }): { amount: number } {
    return { amount: c.input.total }
  }
}

export default class Limits extends Agent {
  override readonly input = z.strictObject({ total: z.number(), send: z.number() })
  override readonly output = z.object({})

  override flow(): AgentFlow {
    return this.step(Plain)
      .approval(Asks)
      .when((c) => c.input.total > 100)
      .within(2, 'days')
      .step(Pay)
      .with((c) => ({ amount: c.input.total > 100 ? c.asks.amount : c.input.send }))
  }
}
