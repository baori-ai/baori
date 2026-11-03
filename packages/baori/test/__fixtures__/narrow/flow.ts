import type { AgentFlow } from '../../../src/index.js'
import { Base } from '../shop/base.js'
import { Assist } from '../shop/helper.js'

export class Narrow extends Base {
  override flow(): AgentFlow {
    return this.step(Assist)
  }
}
