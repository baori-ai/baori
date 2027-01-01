import { z } from 'zod'
import { Agent, step, type AgentFlow } from 'baori'

import { Count } from '../../steps/Count.js'
import { Gather } from '../../steps/Gather.js'

export default class Solo extends Agent {
  override readonly input = z.strictObject({ word: z.string() })
  override readonly output = z.object({ word: z.string() })

  override flow(): AgentFlow {
    const count = () => [step(Count)]
    return this.step(Gather)
      .each('all', (c) => c.batch.words, count)
      .output((c) => ({ word: c.input.word }))
  }
}
