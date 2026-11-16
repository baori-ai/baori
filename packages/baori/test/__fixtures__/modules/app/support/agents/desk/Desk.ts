import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../../src/index.js'
import { Normalize } from '../../../steps/Normalize.js'
import { FindOrder } from '../../tools/FindOrder.js'

export default class Desk extends Agent {
  override readonly input = z.strictObject({ note: z.string(), orderId: z.string() })
  override readonly output = z.object({ total: z.number() })

  override flow(): AgentFlow {
    return this.step(Normalize).step(FindOrder)
  }
}

export class FrontDesk extends Desk {}
