import type { AgentFlow } from '../../../src/index.js'
import { Base } from '../shop/base.js'
import { FindOrder } from './app/tools/FindOrder.js'

export class Bare extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
  }
}
