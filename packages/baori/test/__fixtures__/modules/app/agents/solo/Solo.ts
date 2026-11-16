import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { Normalize } from '../../steps/Normalize.js'

export default class Solo extends Agent {
  override readonly input = z.strictObject({ note: z.string() })
  override readonly output = z.object({ text: z.string() })

  override flow(): AgentFlow {
    return this.step(Normalize)
  }
}
