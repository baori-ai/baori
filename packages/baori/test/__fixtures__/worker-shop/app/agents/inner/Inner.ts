import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { ChecksAtOnce, StartsCheck } from '../../tools/basic.js'
import { Nested } from '../../tools/steps.js'

export default class Inner extends Agent {
  override readonly input = z.strictObject({ subject: z.string() })
  override readonly output = z.object({ kind: z.string() })

  override flow(): AgentFlow {
    return this.step(Nested).step(StartsCheck).optional().step(ChecksAtOnce).optional()
  }
}
