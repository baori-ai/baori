import { Ajv } from 'ajv'
import { Ajv2020, type ValidateFunction } from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

const vendorKeys = (schema: unknown, found = new Set<string>()): Set<string> => {
  if (Array.isArray(schema)) {
    for (const item of schema) vendorKeys(item, found)
  } else if (typeof schema === 'object' && schema !== null) {
    for (const [key, value] of Object.entries(schema)) {
      if (key.startsWith('x-')) found.add(key)
      vendorKeys(value, found)
    }
  }
  return found
}

type RuntimeAjv = Ajv | Ajv2020

/** The draft-07 meta schema ids an outside schema may name; Ajv knows the draft by either form. */
const DRAFT_07 = new Set([
  'http://json-schema.org/draft-07/schema#',
  'http://json-schema.org/draft-07/schema',
])

/** True when the schema names draft-07 in its $schema, as pinned MCP tool schemas often do. */
function isDraft07(schema: object): boolean {
  const named: unknown = (schema as { $schema?: unknown }).$schema
  return typeof named === 'string' && DRAFT_07.has(named)
}

const formats = [
  'int32',
  'int64',
  'float',
  'double',
  'byte',
  'binary',
  'password',
  'date',
  'time',
  'date-time',
  'duration',
  'email',
  'hostname',
  'ipv4',
  'ipv6',
  'uri',
  'uri-reference',
  'uri-template',
  'uuid',
  'regex',
  'json-pointer',
  'relative-json-pointer',
] as const

/**
 * The Ajv of runtime values (RL-2063), one per JSON Schema draft: made on first use, first-error, fast formats. One
 * Ajv cannot hold draft-07 and 2020-12, so a draft-07 schema gets the draft-07 Ajv and every other schema 2020-12. The
 * schema is never rewritten, so a pinned schema keeps its bytes. addUsedSchema false keeps a schema's $id out of the
 * instance, so two outside schemas with the same $id never clash or share a validator. A draft-07 tuple (items as an
 * array) is a plain outside schema, not a mistake to log, so strictTuples is off there.
 */
function makeRuntimeAjv(draft07: boolean, allErrors = false): RuntimeAjv {
  const options = {
    allErrors,
    allowUnionTypes: true,
    strictTypes: false,
    addUsedSchema: false,
  } as const
  const ajv: RuntimeAjv = draft07
    ? new Ajv({ ...options, strictTuples: false })
    : new Ajv2020(options)
  addFormats.default(ajv, {
    mode: 'fast',
    formats: [...formats],
  })
  ajv.addKeyword({ keyword: 'dataClass', schemaType: 'string', valid: true })
  ajv.addKeyword({ keyword: 'untrusted', schemaType: 'boolean', valid: true })
  ajv.addKeyword('example')
  return ajv
}

interface Shared {
  ajv: RuntimeAjv
  added: Set<string>
}

const shared = new Map<boolean, Shared>()
const compiledBySchema = new WeakMap<object, ValidateFunction | Error>()

/**
 * The shared runtime Ajv of the schema's draft, with each x-* vendor keyword of the schema registered once, the first
 * time that Ajv meets it.
 */
function runtimeAjv(schema: object): RuntimeAjv {
  const draft07 = isDraft07(schema)
  let found = shared.get(draft07)
  if (found === undefined) {
    found = { ajv: makeRuntimeAjv(draft07), added: new Set() }
    shared.set(draft07, found)
  }
  for (const key of vendorKeys(schema)) {
    if (found.added.has(key)) continue
    found.ajv.addKeyword(key)
    found.added.add(key)
  }
  return found.ajv
}

/** A validator of a schema that names every problem and not the first only, on an Ajv of its own. */
export function compiledForAll(schema: object): ValidateFunction {
  const ajv = makeRuntimeAjv(isDraft07(schema), true)
  for (const key of vendorKeys(schema)) ajv.addKeyword(key)
  return ajv.compile(schema)
}

/**
 * The compiled validator of a schema: compiled once on the shared runtime Ajv of its draft and kept for as long as the schema
 * object lives, so a check never compiles again. A schema that does not compile throws the same error each time.
 */
export function compiled(schema: object): ValidateFunction {
  let found = compiledBySchema.get(schema)
  if (found === undefined) {
    try {
      found = runtimeAjv(schema).compile(schema)
    } catch (error) {
      found = error instanceof Error ? error : new Error(String(error))
    }
    compiledBySchema.set(schema, found)
  }
  if (found instanceof Error) throw found
  return found
}
