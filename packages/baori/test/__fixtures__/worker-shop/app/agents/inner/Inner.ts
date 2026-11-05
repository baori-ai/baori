import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { InnerStep } from '../../tools/steps.js'

export default class Inner extends Agent {
  override readonly input = z.object({ subject: z.string() })
  override readonly output = z.object({ kind: z.string() })

  override flow(): AgentFlow {
    return this.step(InnerStep)
  }
}
