import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { Echo } from '../../steps/Echo.js'

export default class Beta extends Agent {
  override readonly input = z.strictObject({ note: z.string().optional() })
  override readonly output = z.object({ said: z.string() })
  override flow(): AgentFlow {
    return this.step(Echo).output((c) => ({ said: c.echo }))
  }
}
