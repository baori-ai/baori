import type { Plan } from '@baori/contract'

import { joined } from '../plan-lookup.js'
import { numberedSteps } from '../parts/plan-parts.js'

/**
 * The compiled plan as a read-only file: the plan the view already holds, printed as JSON two spaces deep, each
 * line carrying the number of the step whose object it opens, for the margin. Nothing is read to make it.
 */

export interface FileLine {
  readonly text: string
  readonly step?: number
}

const INDENT = '  '

/** How deep a value sits, and the step numbers by path. */
interface Depth {
  readonly depth: number
  readonly numbers: ReadonlyMap<string, number>
}

/** Where steps sit: the path prefix of a steps list's children, or nothing outside one. */
type Place = string | undefined

const isObject = (value: unknown): value is Readonly<Record<string, unknown>> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const idOf = (value: unknown): string =>
  isObject(value) && typeof value.id === 'string' ? value.id : ''

const deeper = (at: Depth): Depth => ({ ...at, depth: at.depth + 1 })

const padOf = (at: Depth): string => INDENT.repeat(at.depth)

const withLead = (lines: readonly FileLine[], lead: string, tail: string): FileLine[] =>
  lines.map((line, at) => ({
    ...line,
    text: `${at === 0 ? lead : ''}${line.text}${at === lines.length - 1 ? tail : ''}`,
  }))

const printArray = (items: readonly unknown[], at: Depth, place: Place): FileLine[] => {
  if (items.length === 0) return [{ text: '[]' }]
  const inside = deeper(at)
  const inner = items.flatMap((item, index) => {
    const path = place === undefined ? undefined : joined(place, idOf(item))
    const lines = print(item, inside, path)
    return withLead(lines, padOf(inside), index < items.length - 1 ? ',' : '')
  })
  return [{ text: '[' }, ...inner, { text: `${padOf(at)}]` }]
}

const printObject = (
  value: Readonly<Record<string, unknown>>,
  at: Depth,
  path: Place,
): FileLine[] => {
  const keys = Object.keys(value)
  if (keys.length === 0) return [{ text: '{}' }]
  const inside = deeper(at)
  const inner = keys.flatMap((key, index) => {
    const place = key === 'steps' ? path : undefined
    const field = value[key]
    const lines = Array.isArray(field) ? printArray(field, inside, place) : print(field, inside)
    const lead = `${padOf(inside)}${JSON.stringify(key)}: `
    return withLead(lines, lead, index < keys.length - 1 ? ',' : '')
  })
  const step = path === undefined ? undefined : at.numbers.get(path)
  const first: FileLine = step === undefined ? { text: '{' } : { text: '{', step }
  return [first, ...inner, { text: `${padOf(at)}}` }]
}

function print(value: unknown, at: Depth, path?: string): FileLine[] {
  if (Array.isArray(value)) return printArray(value, at, undefined)
  if (isObject(value)) return printObject(value, at, path)
  return [{ text: JSON.stringify(value) }]
}

/** The compiled plan's lines, each opening a numbered step marked with that step's number. */
export const planFile = (plan: Plan): readonly FileLine[] => {
  const numbers = new Map(numberedSteps(plan.steps).map(({ path, number }) => [path, number]))
  return printObject(
    plan as unknown as Readonly<Record<string, unknown>>,
    { depth: 0, numbers },
    '',
  )
}
