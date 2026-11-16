import { z } from 'zod'
import { Agent, type AgentFlow } from 'baori'

import { Reports as ReportsTool } from '../../tools/shop.js'

export default class Reports extends Agent {
  override readonly input = z.strictObject({})
  override readonly output = z.object({ env: z.looseObject({}), flags: z.array(z.string()) })

  override flow(): AgentFlow {
    return this.step(ReportsTool).output((c) => ({ env: c.reports.env, flags: c.reports.flags }))
  }
}
