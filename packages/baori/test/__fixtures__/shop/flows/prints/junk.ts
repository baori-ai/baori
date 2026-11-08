import type { AgentFlow } from '../../../../../src/index.js'
import { FindOrder } from '../../app/tools/FindOrder.js'
import { Base } from '../../base.js'

process.stdout.write('not a plan\n')

export class PrintsJunk extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => ({ orderId: 'x' }))
  }
}
