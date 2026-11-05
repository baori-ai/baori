import { Agent, type AgentFlow } from 'baori'
import { z } from 'zod'

import { CatchesDenial, ReadsNetwork } from '../../tools/shop.js'

export default class Fallback extends Agent {
  override readonly input = z.object({ port: z.number() })
  override readonly output = z.object({})

  override flow(): AgentFlow {
    return this.step(ReadsNetwork).orUse(CatchesDenial)
  }
}
