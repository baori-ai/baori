import type { ConditionCheck, Plan } from '@baori/contract'

import { numberedSteps } from '../parts/plan-parts.js'

/**
 * Try it: what the agent would do for a value, answered by the plan's own approval checks. It exists only when the
 * plan's approvals carry numeric checks that all read one value; otherwise there is no box.
 */

type NumericOp = '>' | '>=' | '<' | '<='

interface NumericCheck {
  readonly read: string
  readonly op: NumericOp
  readonly value: number
}

interface TryRule {
  readonly approvers: readonly string[]
  readonly label: string
  readonly check: NumericCheck
}

export interface TryIt {
  /** The value the checks read, such as order.total. */
  readonly read: string
  readonly min: number
  readonly max: number
  readonly start: number
  readonly rules: readonly TryRule[]
}

/** The answer for one value: the agent goes on alone, or it asks these people. */
export type TryAnswer =
  { readonly alone: true } | { readonly alone: false; readonly asks: readonly TryRule[] }

export const NOT_A_NUMBER = 'Enter a number, like 250'

const NUMERIC = new Set<string>(['>', '>=', '<', '<='])

const numericOf = (check: ConditionCheck | undefined): NumericCheck | undefined =>
  check !== undefined && NUMERIC.has(check.op) && typeof check.value === 'number'
    ? { read: check.read, op: check.op as NumericOp, value: check.value }
    : undefined

const holds = ({ op, value }: NumericCheck, at: number): boolean => {
  if (op === '>') return at > value
  if (op === '>=') return at >= value
  if (op === '<') return at < value
  return at <= value
}

const rulesOf = (plan: Plan): readonly (TryRule | undefined)[] =>
  numberedSteps(plan.steps).flatMap(({ step }) => {
    if (step.kind !== 'approval') return []
    const check = numericOf(step.condition?.check)
    const label = step.condition?.label ?? ''
    return [check === undefined ? undefined : { approvers: step.approvers, label, check }]
  })

/** The Try it box of a plan, or nothing when an approval has no numeric check or the checks read different values. */
export const tryIt = (plan: Plan): TryIt | undefined => {
  const found = rulesOf(plan)
  const rules = found.filter((rule) => rule !== undefined)
  const first = rules[0]
  if (first === undefined || rules.length < found.length) return undefined
  if (rules.some(({ check }) => check.read !== first.check.read)) return undefined
  const values = rules.map(({ check }) => check.value)
  const top = Math.max(...values)
  return {
    read: first.check.read,
    min: Math.min(0, ...values),
    max: top > 0 ? top * 2 : 1,
    start: first.check.value,
    rules,
  }
}

/** What the agent does at a value, by the plan's own checks. */
export const tryAnswer = (box: TryIt, at: number): TryAnswer => {
  const asks = box.rules.filter(({ check }) => holds(check, at))
  return asks.length === 0 ? { alone: true } : { alone: false, asks }
}

/** A typed value as a number, or nothing when it is not one. */
export const parseTry = (text: string): number | undefined => {
  const trimmed = text.trim()
  if (trimmed === '') return undefined
  const value = Number(trimmed)
  return Number.isFinite(value) ? value : undefined
}

/** The answer's plain words: a heading and one line under it. */
export const answerWords = (answer: TryAnswer): { readonly head: string; readonly line: string } =>
  answer.alone
    ? { head: 'Goes on alone', line: 'No person is asked at this value.' }
    : {
        head: `Asks ${[...new Set(answer.asks.flatMap(({ approvers }) => approvers))].join(', ')}`,
        line: answer.asks
          .map(({ label }) => label)
          .filter((label) => label !== '')
          .join('; '),
      }
