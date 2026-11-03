import { z } from 'zod'

import { Agent, type AgentFlow } from 'baori'

import { Verdict } from '../../schemas/verdict.js'
import { ScoreRisk } from '../../steps/ScoreRisk.js'
import { RecentRefunds } from '../../tools/RecentRefunds.js'

export default class FraudCheck extends Agent {
  override readonly key = 'fraud'
  override readonly title = 'Check for fraud'
  override readonly input = z.object({ customerId: z.string(), amount: z.number() })
  override readonly output = Verdict

  override flow(): AgentFlow {
    return this.step(RecentRefunds)
      .step(ScoreRisk)
      .with((c) => ({ count: c.history.count, total: c.history.total, amount: c.input.amount }))
  }
}
