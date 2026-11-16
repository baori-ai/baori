import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { BigRead, Prints } from '../../tools/shop.js'

export default class Alpha extends Agent {
  override readonly input = z.strictObject({ size: z.number() })
  override readonly output = z.object({ said: z.string() })

  override flow(): AgentFlow {
    return this.step(Prints)
      .step(BigRead)
      .output((c) => ({ said: c.prints.said }))
  }
}
