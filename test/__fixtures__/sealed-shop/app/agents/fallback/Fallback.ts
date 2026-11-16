import { z } from 'zod'
import { Agent, type AgentFlow } from 'baori'

import { CatchesDenial, ReadsNetwork } from '../../tools/shop.js'

export default class Fallback extends Agent {
  override readonly input = z.strictObject({ port: z.number() })
  override readonly output = z.object({})

  override flow(): AgentFlow {
    return this.step(ReadsNetwork).orUse(CatchesDenial)
  }
}
