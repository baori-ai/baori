import { CodeStep } from 'baori'

import { Verdict } from '../schemas/verdict.js'

interface Facts {
  readonly count: number
  readonly total: number
  readonly amount: number
}

export class ScoreRisk extends CodeStep {
  override readonly key = 'verdict'
  override readonly title = 'Score the risk'
  override readonly output = Verdict

  override run({ count, total, amount }: Facts): Verdict {
    const score = Math.min(1, count * 0.2 + (total + amount) / 2000)
    return { ok: score < 0.7, score, reason: `${String(count)} refunds in the last 90 days` }
  }
}
