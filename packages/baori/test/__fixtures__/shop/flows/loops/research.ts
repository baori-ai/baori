import { z } from 'zod'

import type { AgentFlow } from '../../../../../src/index.js'
import { CodeStep } from '../../../../../src/index.js'
import { Base } from '../../base.js'
import { Gather } from './loops.js'

export class SplitQuestion extends CodeStep {
  override readonly key = 'parts'
  override readonly output = z.object({ questions: z.array(z.string()) })
}

export class AnswerPart extends CodeStep {
  override readonly key = 'part'
  override readonly output = z.object({ answer: z.string() })
}

export class JoinAnswers extends CodeStep {
  override readonly key = 'joined'
  override readonly output = z.object({
    answer: z.string().optional(),
    again: z.boolean().optional(),
  })
}

export class Gaps extends CodeStep {
  override readonly key = 'gaps'
  override readonly output = z.object({ n: z.number() })
}

const parts = { split: SplitQuestion, branch: AnswerPart, join: JoinAnswers }

const flows = {
  looked: (base: Base) =>
    base
      .step(Gather)
      .research('looked', {
        question: (c) => c.input.note,
        ...parts,
        rounds: 2,
        branches: 6,
        branchWithin: '30s',
      })
      .output(() => ({ total: 1 })),
  badCaps: (base: Base) =>
    base
      .step(Gather)
      .research('looked', {
        question: (c) => c.input.note,
        ...parts,
        rounds: 0,
        branches: 6,
        branchWithin: '30s',
      })
      .output(() => ({ total: 1 })),
  computed: (base: Base) =>
    base
      .step(Gather)
      .research('looked', {
        question: (c) => `${c.input.note}?`,
        ...parts,
        rounds: 1,
        branches: 1,
        branchWithin: '1m',
      })
      .output(() => ({ total: 1 })),
  kept: (base: Base) =>
    base
      .step(Gather)
      .research('looked', {
        question: (c) => c.input.note,
        split: Gaps,
        branch: AnswerPart,
        join: JoinAnswers,
        rounds: 1,
        branches: 1,
        branchWithin: '1h',
      })
      .output(() => ({ total: 1 })),
}

function researched(name: keyof typeof flows): typeof Base {
  const cls = class extends Base {
    override flow(): AgentFlow {
      return flows[name](this)
    }
  }
  return Object.defineProperty(cls, 'name', { value: name.charAt(0).toUpperCase() + name.slice(1) })
}

export const looked = researched('looked')
export const badCaps = researched('badCaps')
export const computed = researched('computed')
export const kept = researched('kept')
