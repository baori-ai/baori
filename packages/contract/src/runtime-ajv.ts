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

/**
 * The one Ajv of runtime values (RL-2063): made on first use, first-error, fast formats. addUsedSchema false keeps a
 * schema's $id out of the instance, so two outside schemas with the same $id never clash or share a validator.
 */
function makeRuntimeAjv(): Ajv2020 {
  const ajv = new Ajv2020({ allowUnionTypes: true, strictTypes: false, addUsedSchema: false })
  addFormats.default(ajv, {
    mode: 'fast',
    formats: [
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
    ],
  })
  ajv.addKeyword({ keyword: 'dataClass', schemaType: 'string', valid: true })
  ajv.addKeyword({ keyword: 'untrusted', schemaType: 'boolean', valid: true })
  ajv.addKeyword('example')
  return ajv
}

let shared: Ajv2020 | undefined
const added = new Set<string>()
const compiledBySchema = new WeakMap<object, ValidateFunction | Error>()

/** The shared runtime Ajv, with each x-* vendor keyword of the schema registered once, the first time it is met. */
function runtimeAjv(schema: object): Ajv2020 {
  shared ??= makeRuntimeAjv()
  for (const key of vendorKeys(schema)) {
    if (added.has(key)) continue
    shared.addKeyword(key)
    added.add(key)
  }
  return shared
}

/**
 * The compiled validator of a schema: compiled once on the shared runtime Ajv and kept for as long as the schema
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
