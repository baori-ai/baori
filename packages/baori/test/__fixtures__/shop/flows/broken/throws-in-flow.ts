import type { AgentFlow } from '../../../../../src/index.js'
import { Base } from '../../base.js'

export class ThrowsInFlow extends Base {
  override flow(): AgentFlow {
    throw new Error('the flow is not ready')
  }
}
