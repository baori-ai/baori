import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../../src/index.js'
import { BigWrite } from '../../../tools/shop.js'

export default class Beta extends Agent {
  override readonly input = z.strictObject({})
  override readonly output = z.object({ said: z.string() })

  override flow(): AgentFlow {
    return this.step(BigWrite).output((c) => ({ said: c.big.said }))
  }
}
