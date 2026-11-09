import { z } from 'zod'

import { type AgentFlow, Tool } from '../../../../src/index.js'
import { Base } from '../base.js'

export class Pair extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).step(FindPerson)
  }
}

export class FindPerson extends Tool {
  static override readonly connection = 'shop'
  override readonly output = z.object({ name: z.string() })
  override readonly input = z.object({ personId: z.string() })
  override readonly key = 'person'
}

export class FindOrder extends Tool {
  static override readonly connection = 'shop'
  override readonly output = z.object({ id: z.string(), total: z.number() })
  override readonly input = z.object({ orderId: z.string() })
  override readonly key = 'order'
}
