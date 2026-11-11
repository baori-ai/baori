import { isObject } from './schema.js'

type Json = Readonly<Record<string, unknown>>

const DEEPEST = 12

const FORMATS: Readonly<Record<string, string>> = {
  'date-time': '2026-01-01T00:00:00Z',
  date: '2026-01-01',
  time: '00:00:00Z',
  email: 'person@example.com',
  uri: 'https://example.com',
  url: 'https://example.com',
  uuid: '00000000-0000-4000-8000-000000000000',
  hostname: 'example.com',
  ipv4: '192.0.2.1',
}

function text(schema: Json): string {
  const known = typeof schema.format === 'string' ? FORMATS[schema.format] : undefined
  const least = typeof schema.minLength === 'number' ? schema.minLength : 0
  return known ?? 'text'.padEnd(least, 'x')
}

function number(schema: Json): number {
  const step = schema.type === 'integer' ? 1 : 0.5
  const { minimum, exclusiveMinimum, maximum, exclusiveMaximum } = schema
  if (typeof exclusiveMinimum === 'number') return exclusiveMinimum + step
  if (typeof minimum === 'number') return minimum
  if (typeof exclusiveMaximum === 'number') return Math.min(0, exclusiveMaximum - step)
  return typeof maximum === 'number' ? Math.min(0, maximum) : 0
}

function list(schema: Json, depth: number): unknown[] {
  const least = typeof schema.minItems === 'number' ? schema.minItems : 1
  if (!isObject(schema.items) || depth >= DEEPEST) return []
  return Array.from({ length: Math.max(least, 1) }, () => valueOf(schema.items, depth + 1))
}

function object(schema: Json, depth: number): Record<string, unknown> {
  const properties = isObject(schema.properties) ? schema.properties : {}
  const fields = Object.keys(properties).map((name) => [name, valueOf(properties[name], depth + 1)])
  return Object.fromEntries(fields) as Record<string, unknown>
}

function typed(type: unknown, schema: Json, depth: number): unknown {
  if (type === 'object' || (type === undefined && isObject(schema.properties))) {
    return object(schema, depth)
  }
  if (type === 'array') return list(schema, depth)
  if (type === 'string') return text(schema)
  if (type === 'integer' || type === 'number') return number(schema)
  return type === 'boolean' ? false : null
}

/** What a schema states a value could be, the first of which is taken. */
function stated(schema: Json): readonly unknown[] {
  const examples = Array.isArray(schema.examples) ? (schema.examples as unknown[]).slice(0, 1) : []
  const choices = Array.isArray(schema.enum) ? (schema.enum as unknown[]).slice(0, 1) : []
  const one = (key: string): unknown[] => (key in schema ? [schema[key]] : [])
  return [...one('example'), ...examples, ...one('default'), ...one('const'), ...choices]
}

function valueOf(schema: unknown, depth: number): unknown {
  if (!isObject(schema)) return null
  const given = stated(schema)
  if (given.length > 0) return given[0]
  const branches = [schema.oneOf, schema.anyOf, schema.allOf].find(Array.isArray) as
    unknown[] | undefined
  if (schema.type === undefined && branches !== undefined && depth < DEEPEST) {
    if (schema.allOf !== branches) return valueOf(branches[0], depth + 1)
    return Object.assign({}, ...branches.map((one) => valueOf(one, depth + 1))) as unknown
  }
  const types = Array.isArray(schema.type) ? (schema.type as unknown[]) : [schema.type]
  return typed(types.find((one) => one !== 'null') ?? types[0], schema, depth)
}

/**
 * A value an output schema accepts, the same every time: the schema's own example, else its
 * default, else its first enum value, else one fixed value for its type. An object gets every
 * field it names and a list one item.
 */
export function exampleOf(schema: unknown): unknown {
  return valueOf(schema, 0)
}
