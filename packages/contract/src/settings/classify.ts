import type { MoneyMinor, SettingDeclaration, SettingValue } from '../types.js'
import {
  declarationOf,
  frameworkStart,
  measureOf,
  sameValue,
  valueProblem,
} from './declarations.js'
import type { SettingRefusal } from './declarations.js'

/** How a change of one setting is classed, computed from its declared change rule and never judged. */
export type ChangeClass = 'narrowing' | 'widening' | 'equivalent' | 'unknown'

/** A class, or a refusal that never classes the change. */
export type Classed = { ok: true; class: ChangeClass } | ({ ok: false } & SettingRefusal)

/** True when the class needs the owner's confirmation: widening, and unknown, which is treated as widening. */
export function needsOwner(change: ChangeClass): boolean {
  return change === 'widening' || change === 'unknown'
}

type Raw = SettingValue['value']

const refused = (refusal: SettingRefusal): Classed => ({ ok: false, ...refusal })
const undeclared = (key: string | undefined): SettingRefusal => ({
  code: 'undeclared-setting',
  sentence: `${String(key)} is not a declared setting; set only a setting of the settings table.`,
})

function bySet(from: string[], to: string[]): ChangeClass {
  if (from.every((role) => to.includes(role))) return 'widening'
  return to.every((role) => from.includes(role)) ? 'narrowing' : 'unknown'
}

function byRule(declaration: SettingDeclaration, from: Raw, to: Raw): ChangeClass {
  const rule = declaration.change
  if (rule === 'label' || sameValue(declaration, from, to)) return 'equivalent'
  if (rule === 'more-is-wider') return bySet(from as string[], to as string[])
  if (rule === 'unknown') return 'unknown'
  const higher = Number(measureOf(declaration, to)) > Number(measureOf(declaration, from))
  const higherIsWider = rule === 'higher-is-wider' || rule === 'on-is-wider'
  return higher === higherIsWider ? 'widening' : 'narrowing'
}

function pairProblem(
  declaration: SettingDeclaration,
  from: SettingValue,
  to: SettingValue,
): SettingRefusal | undefined {
  const name = declaration.name
  if (from.target !== to.target)
    return {
      code: 'wrong-target',
      sentence: `${name} is compared for ${String(from.target)} and ${String(to.target)}; compare values of one target.`,
    }
  if (declaration.type !== 'money') return undefined
  const [a, b] = [(from.value as MoneyMinor).currency, (to.value as MoneyMinor).currency]
  if (a === b) return undefined
  return {
    code: 'currency-differs',
    sentence: `${name} is in ${a} and ${b}, which are never compared; keep the code version's currency, or ship a code version in ${b}.`,
  }
}

/** The old and new values, a missing one taken as the framework's starting value, or undefined when one has none. */
function resolved(
  declaration: SettingDeclaration,
  old: SettingValue | undefined,
  next: SettingValue | undefined,
): [SettingValue, SettingValue] | undefined {
  const start = frameworkStart(declaration, (next ?? old)?.target)
  const [from, to] = [old ?? start, next ?? start]
  return from && to ? [from, to] : undefined
}

/**
 * Classes one change of one setting from its declaration's change rule. A missing old or new value is the
 * framework's starting value when the declaration names one; with none the change is unknown, never equivalent. An
 * undeclared key, a value that does not fit its declaration, two targets, or money in two currencies is refused and
 * never classed.
 */
export function classifyChange(
  declaration: SettingDeclaration | undefined,
  old: SettingValue | undefined,
  next: SettingValue | undefined,
): Classed {
  if (!declaration) return refused(undeclared((next ?? old)?.key))
  const problem = [old, next]
    .map((value) => value && valueProblem(declaration, value))
    .find(Boolean)
  if (problem) return refused(problem)
  const pair = resolved(declaration, old, next)
  if (!pair) return { ok: true, class: 'unknown' }
  const mismatch = pairProblem(declaration, ...pair)
  return mismatch
    ? refused(mismatch)
    : { ok: true, class: byRule(declaration, pair[0].value, pair[1].value) }
}

/** One changed setting of a config change, as Egret shows it: 'Budget per month: 50 to 80 (wider)'. */
export interface ChangeRow {
  key: SettingValue['key']
  target?: string
  old?: Raw
  new?: Raw
  class: ChangeClass
}

/** The changed settings of a config change and its overall class, the widest of its rows. */
export type ConfigChange =
  | { ok: true; rows: ChangeRow[]; class: ChangeClass; needsOwner: boolean }
  | ({ ok: false } & SettingRefusal)

type Indexed = Map<string, SettingValue>
type Refused = Extract<Classed, { ok: false }>

const widest: ChangeClass[] = ['equivalent', 'narrowing', 'unknown', 'widening']
const idOf = (value: SettingValue): string => `${value.key}\n${value.target ?? ''}`

function indexed(values: SettingValue[], samples: Indexed): Indexed | SettingRefusal {
  const found: Indexed = new Map()
  for (const value of values) {
    const id = idOf(value)
    if (found.has(id))
      return {
        code: 'duplicate-setting',
        sentence: `${value.key} is set twice for one target; set it once.`,
      }
    found.set(id, value)
    if (!samples.has(id)) samples.set(id, value)
  }
  return found
}

/** The fields of a row that hold a value, so a missing target, old or new value is left out. */
const present = (fields: Partial<Record<keyof ChangeRow, unknown>>): Partial<ChangeRow> =>
  Object.fromEntries(Object.entries(fields).filter(([, value]) => value !== undefined))

const unchanged = (declaration: SettingDeclaration, [from, to]: (SettingValue | undefined)[]) =>
  from !== undefined && to !== undefined && sameValue(declaration, from.value, to.value)

/** The row of one setting, undefined when its value did not change, or a refusal. */
function rowOf(
  sample: SettingValue,
  start: SettingValue | undefined,
  [old, now]: (SettingValue | undefined)[],
): ChangeRow | Refused | undefined {
  const declaration = declarationOf(sample.key)
  if (!declaration) return { ok: false, ...undeclared(sample.key) }
  const base = start ?? frameworkStart(declaration, sample.target)
  const [from, to] = [old ?? base, now ?? base]
  const classed = classifyChange(declaration, from, to)
  if (!classed.ok) return classed
  if (unchanged(declaration, [from, to])) return undefined
  const fields = present({ target: sample.target, old: from?.value, new: to?.value })
  return { key: sample.key, ...fields, class: classed.class }
}

/**
 * Classes the change from one config version to the next. Without a previous version, and for a key left out of
 * either, the value is the code version's starting value. Gives one row per changed setting and the widest class.
 */
export function classifyConfigChange(
  previous: SettingValue[] | undefined,
  next: SettingValue[],
  starting: SettingValue[],
): ConfigChange {
  const samples: Indexed = new Map()
  const maps = [
    indexed(previous ?? [], samples),
    indexed(next, samples),
    indexed(starting, new Map()),
  ]
  const refusal = maps.find((map): map is SettingRefusal => !(map instanceof Map))
  if (refusal) return { ok: false, ...refusal }
  const [olds, news, starts] = maps as [Indexed, Indexed, Indexed]
  const rows: ChangeRow[] = []
  for (const [id, sample] of samples) {
    const row = rowOf(sample, starts.get(id), [olds.get(id), news.get(id)])
    if (row && 'ok' in row) return row
    if (row) rows.push(row)
  }
  const at = Math.max(0, ...rows.map((row) => widest.indexOf(row.class)))
  const overall = widest[at] ?? 'equivalent'
  return { ok: true, rows, class: overall, needsOwner: needsOwner(overall) }
}
