import type { AgentFlow } from '../../../src/index.js'
import { Base } from '../shop/base.js'
import { FindOrder } from '../shop/app/tools/FindOrder.js'

export class Stray extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
  }
}
