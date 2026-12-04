import type { Step } from '@baori/contract'

import type { Value } from '../../reduce-approval.js'
import type { StepState } from '../../run-state.js'
import { cleanTitle, okSaid, textOf } from '../caption-context.js'
import { moneyWords } from '../words.js'

export type StampTone = 'water' | 'plain' | 'attention' | 'danger' | 'untrusted'

export interface Stamp {
  readonly text: string
  readonly tone: StampTone
}

const SHORT_ANSWER = 24
const ARTICLE = /^(a|an|the) /i

export const stamp = (text: string, tone: StampTone): Stamp => ({ text, tone })

/** The stamp a step gets when it read text the ticket brought in. */
export const UNTRUSTED_STAMP = 'untrusted text'

/** A verb in the past tense: "queue" is "queued", "refund" is "refunded". */
export const past = (verb: string): string => (verb.endsWith('e') ? `${verb}d` : `${verb}ed`)

/** An AI step's stamps: its short answer, or that it wrote a reply, and when it was untrusted. */
export const aiStamps = (state: StepState | undefined): readonly Stamp[] => {
  const output = state?.output
  if (typeof output !== 'string') return []
  if (output.length >= SHORT_ANSWER) return [stamp('reply written', 'water')]
  const untrusted = state?.untrusted === true ? [stamp(UNTRUSTED_STAMP, 'untrusted')] : []
  return [stamp(output, 'water'), ...untrusted]
}

/** What a branch found, in a word: its money when it has some, else its name. */
export const branchWord = (output: unknown, currency: string | undefined): string | undefined => {
  const fields = (output ?? {}) as Value
  const money = fields.total ?? fields.amount
  if (typeof money === 'number') return moneyWords(money, textOf(fields, 'currency') ?? currency)
  return textOf(fields, 'name')
}

/** A sub-agent's verdict: its ok word without "it", or the risk its name is about. */
export const verdictWord = (step: Step | undefined, ok: unknown): Stamp => {
  const inner = step?.kind === 'agent' ? step.plan.steps : []
  const said = inner.map(okSaid).find((found) => found !== undefined)
  if (ok === true) return stamp((said ?? 'ok').replace(/^it /, ''), 'water')
  const agent = textOf(step, 'agent') ?? step?.id ?? 'agent'
  return stamp(`${agent.replace(/-.*$/, '')} risk`, 'danger')
}

/** A change done in words: the tool's last word in the past tense, with the money it moved. */
export const writeWord = (step: Step | undefined, output: unknown, currency?: string): string => {
  const tool = textOf(step, 'tool') ?? step?.id ?? 'change'
  const verb = past(tool.replace(/^.*-/, ''))
  const fields = (output ?? {}) as Value
  return typeof fields.amount === 'number'
    ? `${verb} ${moneyWords(fields.amount, textOf(fields, 'currency') ?? currency)}`
    : verb
}

/** A fallback in words: "Queue a manual refund" is "manual refund queued". */
export const fallbackWord = (step: Step | undefined): string => {
  const title = cleanTitle(step?.title ?? 'use the fallback')
  const verb = title.replace(/ .*$/, '').toLowerCase()
  const object = title.slice(verb.length).trim().replace(ARTICLE, '')
  return `${object} ${past(verb)}`.trim()
}
