import { z } from 'zod'
import { Agent, type AgentFlow } from 'baori'

import { CatchesDenial, Plain, ReadsNetwork } from '../../tools/shop.js'

export default class Lenient extends Agent {
  override readonly input = z.strictObject({ port: z.number() })
  override readonly output = z.object({})

  override flow(): AgentFlow {
    return this.step(ReadsNetwork).optional().step(CatchesDenial).step(Plain)
  }
}
