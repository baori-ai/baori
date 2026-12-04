import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { Ajv2020, type ErrorObject, type Options, type ValidateFunction } from 'ajv/dist/2020.js'

import { isDateTime } from './date-time.js'

const here = dirname(fileURLToPath(import.meta.url))
const schemaDir = join(here, '..', 'schema')

export interface Problem {
  path: string
  message: string
}

export type Checked<T> = { ok: true; value: T } | { ok: false; problems: Problem[] }

/** Reads one JSON Schema of the contract by its file name. */
export function loadSchema(name: string): Record<string, unknown> {
  return JSON.parse(readFileSync(join(schemaDir, name), 'utf8')) as Record<string, unknown>
}

export function newAjv(options: Options = {}): Ajv2020 {
  const ajv = new Ajv2020({ allErrors: true, allowUnionTypes: true, ...options })
  ajv.addFormat('date-time', { type: 'string', validate: isDateTime })
  ajv.addKeyword({ keyword: 'dataClass', schemaType: 'string', valid: true })
  ajv.addKeyword({ keyword: 'x-baori-contract-version', schemaType: 'string', valid: true })
  ajv.addKeyword({ keyword: 'x-open', schemaType: 'boolean', valid: true })
  ajv.addKeyword({ keyword: 'x-known-values', schemaType: 'array', valid: true })
  ajv.addKeyword({ keyword: 'x-reader-pattern', schemaType: 'string', valid: true })
  ajv.addKeyword({ keyword: 'x-baori-route', schemaType: 'string', valid: true })
  ajv.addKeyword({ keyword: 'x-baori-max-body-bytes', schemaType: 'number', valid: true })
  ajv.addKeyword({ keyword: 'x-baori-refusals', schemaType: 'array', valid: true })
  return ajv
}

const ajv = newAjv()

/** The plan schema, added first because the other schemas refer to its definitions. */
const deferred: (() => unknown)[] = []

export const planSchema: Record<string, unknown> = loadSchema('plan.json')
ajv.addSchema(planSchema)

/**
 * One schema of the contract, compiled the first time it checks a value. A schema with an $id is
 * registered at once so another schema can refer to it, but compiling waits: a process that loads the
 * contract and checks little, such as each sealed worker child, does not pay to compile every schema.
 */
export function validator<T>(schema: Record<string, unknown>): ValidateFunction<T> {
  const id = schema.$id
  if (typeof id === 'string' && !(id in ajv.schemas)) ajv.addSchema(schema)
  let compiled: ValidateFunction<T> | undefined
  const compile = (): ValidateFunction<T> => (compiled ??= ajv.compile<T>(schema))
  deferred.push(compile)
  const lazy = ((value: unknown) => {
    const check = compile()
    const ok = check(value)
    lazy.errors = check.errors ?? null
    return ok
  }) as ValidateFunction<T>
  return lazy
}

/**
 * Compiles the schema of every validator the contract made, and says how many: a test calls it so a schema that
 * cannot compile fails there, not at the first value a worker step or the guard checks against it.
 */
export function compileEverySchema(): number {
  for (const compile of deferred) compile()
  return deferred.length
}

/** One problem of an Ajv error; an unknown key is named, so the person knows which key to remove. */
function toProblem({ instancePath, message = 'invalid', params }: ErrorObject): Problem {
  const unknown = (params as { additionalProperty?: unknown } | undefined)?.additionalProperty
  if (typeof unknown === 'string')
    return { path: instancePath || '/', message: `must NOT have additional property ${unknown}` }
  return { path: instancePath || '/', message }
}

/** Runs a compiled validator and gives the value or the problems found. */
export function run<T>(fn: ValidateFunction<T>, value: unknown): Checked<T> {
  if (fn(value)) return { ok: true, value }
  return { ok: false, problems: (fn.errors ?? []).map(toProblem) }
}
