import { z } from 'zod'
import { Agent, type AgentFlow } from 'baori'

import { Pay, Plain, WritesNetwork } from '../../tools/shop.js'

export default class WriteDenied extends Agent {
  override readonly input = z.strictObject({ port: z.number() })
  override readonly output = z.object({})

  override flow(): AgentFlow {
    return this.step(WritesNetwork)
      .step(Plain)
      .step(Pay)
      .with(() => ({ amount: 1 }))
  }
}
