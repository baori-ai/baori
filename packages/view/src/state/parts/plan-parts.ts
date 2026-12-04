import type { Plan, Step } from '@baori/contract'

import { grouped, joined } from '../plan-lookup.js'

/**
 * The plan's parts, derived by the view: the compiled plan carries no part, so the steps are numbered in reading order
 * and cut into parts at the plan's own decision points (after a gate or an approval) and at a row width cap; rows that
 * only decide, one after another, join into one Decide row. Each part
 * is named from a fixed plain-word table by what it holds. The stage, the step rail, Source and Policies all number
 * steps from here, so they agree.
 */

/** One numbered step: a step that is not a group, in reading order, from 1. */
export interface NumberedStep {
  readonly number: number
  readonly path: string
  readonly step: Step
}

/** One place in a row: a single step, or the steps of a parallel group as one Both at once box. */
export interface Slot {
  readonly kind: 'one' | 'both'
  readonly steps: readonly NumberedStep[]
}

export type PartName = 'Understand' | 'Check' | 'Decide' | 'Act' | 'Close'

export interface Part {
  readonly number: number
  readonly name: PartName
  readonly slots: readonly Slot[]
  readonly steps: readonly NumberedStep[]
}

/** The most room one row, so one part, takes: a single step takes 1, a Both at once box 2. */
export const ROW_CAP = 5

export const BOTH_AT_ONCE = 'Both at once'

const leavesOf = (steps: readonly Step[], prefix: string): readonly [string, Step][] =>
  steps.flatMap((step) => {
    const path = joined(prefix, step.id)
    const inner = grouped(step)
    return inner === undefined ? [[path, step] as [string, Step]] : leavesOf(inner, path)
  })

/** Every step that is not a group, numbered in reading order. */
export const numberedSteps = (steps: readonly Step[]): readonly NumberedStep[] =>
  leavesOf(steps, '').map(([path, step], at) => ({ number: at + 1, path, step }))

interface RawSlot {
  readonly kind: Slot['kind']
  readonly leaves: readonly [string, Step][]
}

const rawSlots = (steps: readonly Step[], prefix: string): readonly RawSlot[] =>
  steps.flatMap((step): readonly RawSlot[] => {
    const path = joined(prefix, step.id)
    const inner = grouped(step)
    if (inner === undefined) return [{ kind: 'one', leaves: [[path, step]] }]
    if (step.kind !== 'parallel') return rawSlots(inner, path)
    return [{ kind: 'both', leaves: leavesOf(inner, path) }]
  })

/** The plan's places in reading order, numbered the same way numberedSteps numbers them. */
const slotsOf = (steps: readonly Step[]): readonly Slot[] => {
  let number = 0
  return rawSlots(steps, '').map(({ kind, leaves }) => ({
    kind,
    steps: leaves.map(([path, step]) => {
      number += 1
      return { number, path, step }
    }),
  }))
}

const widthOf = (slot: Slot): number => (slot.kind === 'both' ? 2 : 1)

const decides = (slot: Slot): boolean =>
  slot.steps.some(({ step }) => step.kind === 'gate' || step.kind === 'approval')

/** The slots cut into rows: after a decision point, and before a slot that would pass the cap. */
export const cutRows = (slots: readonly Slot[], cap = ROW_CAP): readonly (readonly Slot[])[] => {
  const rows: Slot[][] = []
  let row: Slot[] = []
  let width = 0
  for (const slot of slots) {
    if (row.length > 0 && width + widthOf(slot) > cap) {
      rows.push(row)
      row = []
      width = 0
    }
    row.push(slot)
    width += widthOf(slot)
    if (decides(slot)) {
      rows.push(row)
      row = []
      width = 0
    }
  }
  return row.length > 0 ? [...rows, row] : rows
}

const decisionOnly = (row: readonly Slot[]): boolean =>
  row.every((slot) =>
    slot.steps.every(({ step }) => step.kind === 'gate' || step.kind === 'approval'),
  )

const rowWidth = (row: readonly Slot[]): number => row.reduce((sum, slot) => sum + widthOf(slot), 0)

/** Consecutive rows that only decide join into one Decide row while they fit the cap, so no row holds a lone yes. */
export const joinDecisions = (
  rows: readonly (readonly Slot[])[],
  cap = ROW_CAP,
): readonly (readonly Slot[])[] => {
  const joined: (readonly Slot[])[] = []
  for (const row of rows) {
    const last = joined.at(-1)
    if (
      last !== undefined &&
      decisionOnly(last) &&
      decisionOnly(row) &&
      rowWidth(last) + rowWidth(row) <= cap
    ) {
      joined[joined.length - 1] = [...last, ...row]
      continue
    }
    joined.push(row)
  }
  return joined
}

const holds = (steps: readonly NumberedStep[], test: (step: Step) => boolean): boolean =>
  steps.some(({ step }) => test(step))

const writes = (step: Step): boolean => step.kind === 'tool' && step.access === 'write'

/** A part's name by place, then by what it holds: first Understand, last Close, approvals Decide, writes Act. */
export const partName = (at: number, count: number, steps: readonly NumberedStep[]): PartName => {
  if (at === 0) return 'Understand'
  if (at === count - 1) return 'Close'
  if (holds(steps, (step) => step.kind === 'approval')) return 'Decide'
  return holds(steps, writes) ? 'Act' : 'Check'
}

/** The plan's parts in reading order; every numbered step is in exactly one part, once. */
export const planParts = (plan: Plan, cap = ROW_CAP): readonly Part[] => {
  const rows = joinDecisions(cutRows(slotsOf(plan.steps), cap), cap)
  return rows.map((slots, at) => {
    const steps = slots.flatMap((slot) => slot.steps)
    return { number: at + 1, name: partName(at, rows.length, steps), slots, steps }
  })
}

/** The part each step path sits in, by path. */
export const partOfPath = (parts: readonly Part[]): ReadonlyMap<string, Part> =>
  new Map(parts.flatMap((part) => part.steps.map(({ path }) => [path, part] as const)))
