import { CodeStep } from 'baori'

import { Verdict } from '../schemas/Verdict.js'

interface Facts {
  readonly count: number
  readonly total: number
  readonly amount: number
}

export class ScoreRisk extends CodeStep {
  readonly key = 'verdict'
  readonly title = 'Score the risk'
  readonly output = Verdict

  run({ count, total, amount }: Facts): Verdict {
    const score = Math.min(1, count * 0.2 + (total + amount) / 2000)
    const refunds = count === 1 ? 'refund' : 'refunds'
    return { ok: score < 0.7, score, reason: `${String(count)} ${refunds} in the last 90 days` }
  }
}
