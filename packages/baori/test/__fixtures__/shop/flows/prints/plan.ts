import type { AgentFlow } from '../../../../../src/index.js'
import { FindOrder } from '../../app/tools/FindOrder.js'
import { Base } from '../../base.js'

process.stdout.write(`${JSON.stringify({ plan: { plan: 1, agent: 'shop', steps: [] } })}\n`)

export class PrintsPlan extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => ({ orderId: 'x' }))
  }
}
