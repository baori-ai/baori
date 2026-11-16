import { z } from 'zod'

import { type AgentFlow, Tool } from '../../../../../src/index.js'
import { Base } from '../../base.js'

export class FindOrder extends Tool {
  static override readonly connection = 'shop'
  override readonly key = 'order'
  override readonly input = z.strictObject({ orderId: z.string() })
  override readonly output = z.object({ id: z.string(), total: z.number() })
}

export class FindPerson extends Tool {
  static override readonly connection = 'shop'
  override readonly key = 'person'
  override readonly input = z.strictObject({ personId: z.string() })
  override readonly output = z.object({ name: z.string() })
}

export class Pair extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).step(FindPerson)
  }
}
