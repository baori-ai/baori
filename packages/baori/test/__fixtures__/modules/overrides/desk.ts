import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../src/index.js'
import Desk from '../app/support/agents/desk/Desk.js'
import { PostEntry } from '../app/finance/tools/PostEntry.js'

export class OtherDesk extends Desk {}

export class Stranger extends Agent {
  override readonly input = z.strictObject({ text: z.string() })
  override readonly output = z.object({ posted: z.boolean() })

  override flow(): AgentFlow {
    return this.step(PostEntry)
  }
}
