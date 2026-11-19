import type { StepClass } from './context.js'
import type { FlowNode } from './nodes.js'

/** A deadline as the plan writes it: 30s, 5m, 1h. */
export type Within = `${number}${'s' | 'm' | 'h'}`

/**
 * The parts of a research line (B16): split turns the question into small questions, branch answers one small
 * question and runs once per small question in lanes, and join takes every answer and gap and gives the answer, or
 * { again: true } for another round. The caps end it: the most rounds, the most branches over every round, and the
 * deadline of each branch.
 */
export interface ResearchParts<C> {
  readonly question: (c: C) => unknown
  readonly split: StepClass
  readonly branch: StepClass
  readonly join: StepClass
  readonly rounds: number
  readonly branches: number
  readonly branchWithin: Within
}

/** A research line's caps, as its node keeps them. */
export interface ResearchCaps {
  readonly rounds: number
  readonly branches: number
  readonly branchWithin: string
}

/** A research step's output: the answer the join gave, the gaps left, and how many rounds ran. */
export interface Researched {
  readonly answer: unknown
  readonly gaps: readonly { readonly question: string; readonly reason: string }[]
  readonly rounds: number
}

/** The line a research verb records: the question as its list mapping, the three steps as its entries. */
export function researchLine<C>(id: string, parts: ResearchParts<C>): Omit<FlowNode, 'line'> {
  const entries = [parts.split, parts.branch, parts.join].map((target, index): FlowNode => ({
    kind: 'step',
    line: index + 1,
    target,
  }))
  const { rounds, branches, branchWithin } = parts
  return {
    kind: 'research',
    id,
    list: parts.question,
    entries,
    research: { rounds, branches, branchWithin },
  }
}
