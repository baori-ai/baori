import { z } from 'zod'

import { Agent, type AgentFlow } from 'baori'

import { Verdict } from '../../schemas/Verdict.js'
import { ScoreRisk } from '../../steps/ScoreRisk.js'
import { RecentRefunds } from '../../tools/RecentRefunds.js'

export default class FraudCheck extends Agent {
  readonly key = 'fraud'
  readonly title = 'Check for fraud'
  readonly input = z.strictObject({
    customerId: z.string().meta({ trusted: true }),
    total: z.number(),
  })
  readonly output = Verdict

  flow(): AgentFlow {
    return this.step(RecentRefunds)
      .step(ScoreRisk)
      .with((c) => ({ count: c.history.count, total: c.history.total, amount: c.input.total }))
  }
}
