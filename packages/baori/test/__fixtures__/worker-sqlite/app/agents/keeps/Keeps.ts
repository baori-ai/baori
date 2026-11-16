import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { KeepsIt } from '../../tools/KeepsIt.js'

export default class Keeps extends Agent {
  override readonly input = z.strictObject({})
  override readonly output = z.object({ kept: z.boolean() })

  override flow(): AgentFlow {
    return this.step(KeepsIt)
  }
}
