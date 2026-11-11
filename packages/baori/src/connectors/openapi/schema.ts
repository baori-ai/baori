type Json = Readonly<Record<string, unknown>>

/** Whether a value is a JSON object, not a list and not null. */
export const isObject = (value: unknown): value is Json =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const DROPPED = new Set(['nullable', 'xml', 'externalDocs', 'discriminator'])
const VALUES = new Set(['example', 'examples', 'default', 'enum', 'const'])
const MAPS = new Set(['properties', 'patternProperties', '$defs', 'definitions'])
const LIMITS: Readonly<Record<string, string>> = {
  exclusiveMinimum: 'minimum',
  exclusiveMaximum: 'maximum',
}
const EXCLUSIVE: Readonly<Record<string, string>> = {
  minimum: 'exclusiveMinimum',
  maximum: 'exclusiveMaximum',
}

function typeOf(schema: Json): unknown {
  if (schema.nullable !== true || typeof schema.type !== 'string') return schema.type
  return [schema.type, 'null']
}

const eachValue = (map: unknown): unknown =>
  isObject(map)
    ? Object.fromEntries(Object.entries(map).map(([name, one]) => [name, jsonSchema(one)]))
    : map

/** OpenAPI 3.0 writes an exclusive limit as yes or no beside the limit; 2020-12 as the number. */
function limit(schema: Json, key: string, value: unknown): [string, unknown][] | undefined {
  const beside = LIMITS[key]
  if (beside !== undefined && typeof value === 'boolean') {
    return value && typeof schema[beside] === 'number' ? [[key, schema[beside]]] : []
  }
  const exclusive = EXCLUSIVE[key]
  return exclusive !== undefined && schema[exclusive] === true ? [] : undefined
}

function keyword(schema: Json, key: string, value: unknown): [string, unknown][] {
  if (DROPPED.has(key)) return []
  if (key === 'type') return [[key, typeOf(schema)]]
  if (VALUES.has(key)) return [[key, value]]
  if (MAPS.has(key)) return [[key, eachValue(value)]]
  return limit(schema, key, value) ?? [[key, jsonSchema(value)]]
}

/**
 * A schema of an API description as JSON Schema 2020-12: OpenAPI 3.0's nullable becomes a null in
 * the type, its yes or no exclusive limits become numbers, and its own words that no schema
 * checker reads are left out. Everything else stays as written, key by key.
 */
export function jsonSchema(schema: unknown): unknown {
  if (Array.isArray(schema)) return schema.map(jsonSchema)
  if (!isObject(schema)) return schema
  const fields = Object.entries(schema).flatMap(([key, value]) => keyword(schema, key, value))
  return Object.fromEntries(fields)
}
