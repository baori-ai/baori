import type { AgentFlow } from '../../../src/index.js'
import { Base } from '../shop/base.js'
import { PayBack } from '../shop/app/tools/PayBack.js'

export class Clash extends Base {
  override flow(): AgentFlow {
    return this.step(PayBack).with((c) => ({ orderId: c.input.orderId, amount: 1 }))
  }
}
