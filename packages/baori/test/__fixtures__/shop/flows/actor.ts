import type { AgentFlow } from '../../../../src/index.js'
import { Base } from '../base.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { FindPerson } from '../app/tools/FindPerson.js'

export class ByActor extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .with((c) => ({ orderId: `${c.actor.kind}-${c.input.orderId}` }))
      .step(FindPerson)
      .when((c) => c.actor.kind === 'api-key')
      .output((c) => ({ total: c.order.total }))
  }
}
