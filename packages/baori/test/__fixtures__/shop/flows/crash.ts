import { readFileSync } from 'node:fs'

import type { AgentFlow } from '../../../../src/index.js'
import { Base } from '../base.js'
import { FindOrder } from '../app/tools/FindOrder.js'

const seen = readFileSync('/etc/hosts', 'utf8').length

export class Crash extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).when(() => seen > 0)
  }
}
