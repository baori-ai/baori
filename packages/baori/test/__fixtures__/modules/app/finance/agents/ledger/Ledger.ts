import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../../src/index.js'
import Solo from '../../../agents/solo/Solo.js'
import { Normalize } from '../../../steps/Normalize.js'
import Desk from '../../../support/agents/desk/Desk.js'
import { PostEntry } from '../../tools/PostEntry.js'

export default class Ledger extends Agent {
  override readonly input = z.strictObject({ note: z.string(), orderId: z.string() })
  override readonly output = z.object({ posted: z.boolean() })

  override flow(): AgentFlow {
    return this.step(Normalize).step(PostEntry).step(Desk).step(Solo)
  }
}
