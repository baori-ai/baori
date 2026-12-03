import type { ValidateFunction } from 'ajv/dist/2020.js'

import { loadSchema, newAjv } from '../validate.js'
import {
  settingTableData,
  type MoneyMinor,
  type SettingDeclaration,
  type SettingTable,
  type SettingValue,
} from '../types.js'

/** The settings table, each setting once, as the settingTable const of code-settings.json declares it. */
export const settingTable: Readonly<SettingTable> = settingTableData

/** The stable code beside each refusal sentence of the settings functions. */
export type SettingRefusalCode =
  | 'undeclared-setting'
  | 'other-setting'
  | 'wrong-type'
  | 'wrong-target'
  | 'host-not-exact'
  | 'out-of-bounds'
  | 'currency-differs'
  | 'duplicate-setting'

/** A refusal: a stable code and one sentence that names the setting and the fix. */
export interface SettingRefusal {
  code: SettingRefusalCode
  sentence: string
}

const byKey = new Map(settingTable.map((row) => [row.key, row]))

/** The declaration of one setting by its key, or undefined when the table does not declare it. */
export function declarationOf(key: string): SettingDeclaration | undefined {
  return byKey.get(key as SettingDeclaration['key'])
}

const unitSeconds: Record<string, number> = { s: 1, m: 60, h: 3600, d: 86400, w: 604800 }

/** The length of a duration such as 90s, 1h or 2d in seconds, or undefined when the text is not a duration. */
export function durationSeconds(text: string): number | undefined {
  if (!/^[0-9]{1,9}[smhdw]$/.test(text)) return undefined
  return Number(text.slice(0, -1)) * (unitSeconds[text.slice(-1)] ?? Number.NaN)
}

type Measure = (value: unknown) => number | undefined

const isMoney = (value: unknown): value is MoneyMinor =>
  typeof value === 'object' &&
  value !== null &&
  typeof (value as MoneyMinor).amount_minor === 'number'
const whole: Measure = (value) => (typeof value === 'number' ? value : undefined)
const length: Measure = (value) => (typeof value === 'string' ? value.length : undefined)

const measures: Record<SettingDeclaration['unit'], Measure> = {
  'on-off': (value) => (typeof value === 'boolean' ? Number(value) : undefined),
  'minor-units': (value) => (isMoney(value) ? value.amount_minor : undefined),
  seconds: (value) => (typeof value === 'string' ? durationSeconds(value) : undefined),
  roles: (value) => (Array.isArray(value) ? value.length : undefined),
  characters: length,
  approvers: whole,
  'runs-per-day': whole,
}

/** A value as a number in its declaration's unit, the one quantity its bounds count, or undefined when it has no such number. */
export function measureOf(
  declaration: SettingDeclaration,
  value: SettingValue['value'],
): number | undefined {
  return measures[declaration.unit](value)
}

const ajv = newAjv()
ajv.addSchema(loadSchema('common.json'))
const shapeOf: ValidateFunction = ajv.compile({
  $ref: 'https://baori.ai/schema/common/v1.json#/$defs/settingValue',
})

const refuse = (code: SettingRefusalCode, sentence: string): SettingRefusal => ({ code, sentence })

function targetProblem(
  declaration: SettingDeclaration,
  target: string | undefined,
): SettingRefusal | undefined {
  const { name, target: kind } = declaration
  if (target === undefined)
    return kind === 'agent'
      ? undefined
      : refuse('wrong-target', `${name} is set for one ${kind}; name the ${kind} as its target.`)
  if (kind === 'agent')
    return refuse('wrong-target', `${name} is set for the whole agent; leave the target out.`)
  if (kind === 'host' && !/^[a-z0-9][a-z0-9.-]*$/.test(target))
    return refuse(
      'host-not-exact',
      `${name} ${target} is not an exact host; name the declared candidate host in lower case, without a wildcard.`,
    )
  return undefined
}

/**
 * Checks one value against its declaration: the same key, the declared type and target, and a measure inside the
 * inclusive bounds. Gives a refusal with a stable code, or undefined when the value fits its declaration.
 */
export function valueProblem(
  declaration: SettingDeclaration,
  value: SettingValue,
): SettingRefusal | undefined {
  const { name, type, bounds } = declaration
  if (value.key !== declaration.key)
    return refuse(
      'other-setting',
      `The value is for ${value.key}, not ${name}; compare values of one setting.`,
    )
  const measure = value.type === type ? measureOf(declaration, value.value) : undefined
  if (measure === undefined)
    return refuse('wrong-type', `${name} takes a ${type} value; write the value as a ${type}.`)
  if (measure < bounds.min || measure > bounds.max)
    return refuse(
      'out-of-bounds',
      `${name} must lie between ${String(bounds.min)} and ${String(bounds.max)} ${declaration.unit}; ${String(measure)} is outside, so set a value within them.`,
    )
  if (!shapeOf(value))
    return refuse(
      'wrong-type',
      `${name} is not written in the ${type} shape; write it as its type names.`,
    )
  return targetProblem(declaration, value.target)
}

/** The framework's starting value of a setting, for one target, or undefined when the code must state it. */
export function frameworkStart(
  declaration: SettingDeclaration,
  target: string | undefined,
): SettingValue | undefined {
  const value = declaration.framework_start
  if (value === undefined) return undefined
  const start: SettingValue = { key: declaration.key, type: declaration.type, value }
  return target === undefined ? start : { ...start, target }
}

const sameSet = (a: string[], b: string[]): boolean =>
  a.length === b.length && a.every((role) => b.includes(role))

/** True when two values of one setting are the same: durations by length, roles as a set, text exactly. */
export function sameValue(
  declaration: SettingDeclaration,
  a: SettingValue['value'],
  b: SettingValue['value'],
): boolean {
  if (declaration.unit === 'characters') return a === b
  if (declaration.unit === 'roles') return sameSet(a as string[], b as string[])
  return measureOf(declaration, a) === measureOf(declaration, b)
}
