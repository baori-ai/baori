import type { Connection } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import { isObject } from '../openapi/schema.js'
import { sqlShape } from './statement-sql.js'

const FILE = 'config/connections.ts'

/** The Postgres types a statement parameter or column may have. */
export const SQL_TYPES = [
  'text',
  'integer',
  'bigint',
  'numeric',
  'boolean',
  'date',
  'timestamptz',
  'uuid',
  'jsonb',
] as const

export type SqlType = (typeof SQL_TYPES)[number]

const CLASSES = new Set(['public', 'internal', 'personal', 'secret'])
const NAME = /^[a-z][a-z0-9-]*$/u
const PARAM = /^[a-z][A-Za-z0-9]*$/u
const UNIT: Readonly<Record<string, number>> = { ms: 1, s: 1000, m: 60_000, h: 3_600_000 }
const BOUND = { bytes: 1 << 20, ceiling: 16 * (1 << 20), timeout: 30_000 }

/** One statement as the build checked it: everything the guard and the tool need, the time limit in milliseconds. */
export interface Checked {
  readonly name: string
  readonly access: 'read' | 'write'
  readonly description: string
  readonly sql: string
  readonly params: readonly { readonly name: string; readonly type: SqlType }[]
  readonly maxRows: number
  readonly maxBytes: number
  readonly timeout: number
  readonly columns: Readonly<Record<string, { readonly type: SqlType; readonly dataClass: string }>>
  readonly examples?: readonly Record<string, unknown>[]
}

type Refuse = (problem: string) => never

const isType = (value: unknown): value is SqlType => SQL_TYPES.includes(value as SqlType)
const whole = (value: unknown): value is number => Number.isInteger(value) && (value as number) > 0

function millisOf(value: unknown): number | undefined {
  const match = typeof value === 'string' ? /^(\d+)(ms|s|m|h)$/u.exec(value) : null
  const unit = match?.[2] === undefined ? undefined : UNIT[match[2]]
  return match === null || unit === undefined ? undefined : Number(match[1]) * unit
}

function paramsOf(given: unknown, refuse: Refuse): Checked['params'] {
  const list = Array.isArray(given)
    ? (given as unknown[])
    : given === undefined
      ? []
      : refuse('has params that are no list')
  const params = list.map((param) => {
    const { name, type } = isObject(param) ? param : {}
    if (typeof name !== 'string' || !PARAM.test(name)) refuse('has a parameter with no plain name')
    if (!isType(type)) refuse(`gives the parameter ${name} no type of ${SQL_TYPES.join(', ')}`)
    return { name, type }
  })
  if (new Set(params.map(({ name }) => name)).size !== params.length)
    refuse('names a parameter twice')
  return params
}

function checkSql(sql: unknown, params: Checked['params'], refuse: Refuse): string {
  if (typeof sql !== 'string' || sql.trim() === '') return refuse('has no sql')
  const { commands, placeholders } = sqlShape(sql)
  if (commands !== 1) refuse('holds more than one command. Give each statement one command')
  const unmatched = [...placeholders].find((at) => at < 1 || at > params.length)
  if (unmatched !== undefined) refuse(`names $${String(unmatched)}, which no parameter fills`)
  const unused = params.findIndex((_, at) => !placeholders.has(at + 1))
  if (unused !== -1) refuse(`declares the parameter ${String(params[unused]?.name)}, used as no $n`)
  return sql
}

function columnsOf(given: unknown, refuse: Refuse): Checked['columns'] {
  if (given !== undefined && !isObject(given)) refuse('has columns that are no object')
  const entries = Object.entries(isObject(given) ? given : {}).map(([name, column]) => {
    const { type, dataClass } = isObject(column) ? column : {}
    if (!isType(type)) refuse(`gives the column ${name} no type of ${SQL_TYPES.join(', ')}`)
    if (typeof dataClass !== 'string' || !CLASSES.has(dataClass))
      refuse(`gives the column ${name} no data class. Mark it public, internal, personal or secret`)
    return [name, { type, dataClass }] as const
  })
  return Object.fromEntries(entries)
}

function limitsOf(given: Record<string, unknown>, live: Connection['live'], refuse: Refuse) {
  const { maxRows, maxBytes, timeout } = given
  if (!whole(maxRows)) refuse('has no row limit. Give maxRows, a whole number above 0')
  const bytes = live?.maxAnswer ?? BOUND.bytes
  if (!whole(maxBytes)) refuse('has no size limit. Give maxBytes, a whole number of bytes')
  if (maxBytes > Math.min(bytes, BOUND.ceiling))
    refuse(`has maxBytes above live.maxAnswer, ${String(bytes)} bytes, and 16 MiB is the most`)
  return { maxRows, maxBytes, timeout: timeLimit(timeout, live, refuse) }
}

function timeLimit(timeout: unknown, live: Connection['live'], refuse: Refuse): number {
  const millis = millisOf(timeout)
  if (millis === undefined || millis === 0) refuse("has no time limit. Give timeout, such as '5s'")
  const bound = millisOf(live?.timeout) ?? BOUND.timeout
  if (millis > bound) refuse(`has a timeout above the live timeout of ${String(bound)}ms`)
  return millis
}

function examplesOf(given: unknown, columns: Checked['columns'], refuse: Refuse) {
  if (given === undefined) return {}
  if (!Array.isArray(given) || !given.every(isObject))
    refuse('has examples that are no list of rows')
  const rows = given as Record<string, unknown>[]
  const stray = rows.flatMap(Object.keys).find((key) => !Object.hasOwn(columns, key))
  if (stray !== undefined)
    refuse(`has an example row with the column ${stray}, which it does not declare`)
  return { examples: rows }
}

/**
 * One declared statement, checked: a name, read or write, one command of fixed SQL whose every $n
 * a typed parameter fills and every parameter is used, row, size and time limits within the
 * live policy, and a type and a data class for each column. Anything else stops the build.
 */
export function checkStatement(
  connection: string,
  [name, given]: readonly [string, unknown],
  live: Connection['live'],
): Checked {
  const refuse: Refuse = (problem) => {
    throw badSetting(FILE, connection, `has the statement ${name}, which ${problem}`)
  }
  if (!NAME.test(name) || name.length > 64) refuse('has no plain name of a-z, 0-9 and -')
  if (!isObject(given)) return refuse('is no object')
  const { access, description } = given
  if (access !== 'read' && access !== 'write') return refuse('is not marked read or write')
  const params = paramsOf(given.params, refuse)
  const sql = checkSql(given.sql, params, refuse)
  const columns = columnsOf(given.columns, refuse)
  const told =
    typeof description === 'string' ? description : `Runs the ${access} statement ${name}.`
  const limits = limitsOf(given, live, refuse)
  const examples = examplesOf(given.examples, columns, refuse)
  return { name, access, description: told, sql, params, ...limits, columns, ...examples }
}
