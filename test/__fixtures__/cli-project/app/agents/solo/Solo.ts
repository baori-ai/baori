import { z } from 'zod'
import { Agent, type AgentFlow } from 'baori'

import { Held } from '../../tools/Held.js'

export default class Solo extends Agent {
  override readonly input = z.strictObject({ word: z.string() })
  override readonly output = z.object({ word: z.string() })

  override flow(): AgentFlow {
    return this.step(Held).output((c) => ({ word: c.held.word }))
  }
}
