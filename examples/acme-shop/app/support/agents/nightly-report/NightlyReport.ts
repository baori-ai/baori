import { z } from 'zod'

import { Agent, type AgentFlow } from 'baori'

import { CountRefunds } from '../../steps/CountRefunds.js'

export default class NightlyReport extends Agent {
  readonly title = 'Report the returned orders'
  readonly input = z.strictObject({})
  readonly output = z.object({ returned: z.number() })

  flow(): AgentFlow {
    return this.step(CountRefunds).output((c) => ({ returned: c.returned }))
  }
}
