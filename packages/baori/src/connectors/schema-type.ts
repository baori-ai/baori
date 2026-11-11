const DEEPEST = 12

const scalars: Readonly<Record<string, string>> = {
  string: 'string',
  number: 'number',
  integer: 'number',
  boolean: 'boolean',
  null: 'null',
}

type Json = Readonly<Record<string, unknown>>

const isObject = (value: unknown): value is Json =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const literal = (value: unknown): string =>
  value === null || ['string', 'number', 'boolean'].includes(typeof value)
    ? JSON.stringify(value)
    : 'unknown'

const union = (types: readonly string[]): string => {
  const unique = [...new Set(types)]
  if (unique.length === 0 || unique.includes('unknown')) return 'unknown'
  return unique.length === 1 ? String(unique[0]) : `(${unique.join(' | ')})`
}

function objectType(schema: Json, depth: number): string {
  const properties = isObject(schema.properties) ? schema.properties : {}
  const required = Array.isArray(schema.required) ? (schema.required as unknown[]) : []
  const members = Object.keys(properties)
    .sort()
    .map((name) => {
      const mark = required.includes(name) ? '' : '?'
      return `readonly ${JSON.stringify(name)}${mark}: ${typeOf(properties[name], depth + 1)}`
    })
  const open = schema.additionalProperties !== false
  if (members.length === 0) return open ? 'Record<string, unknown>' : 'Record<string, never>'
  const rest = open ? ['readonly [key: string]: unknown'] : []
  return `{ ${[...members, ...rest].join('; ')} }`
}

function typed(type: string, schema: Json, depth: number): string {
  if (type === 'array') return `readonly ${typeOf(schema.items, depth + 1)}[]`
  if (type === 'object') return objectType(schema, depth)
  return scalars[type] ?? 'unknown'
}

function typeOf(schema: unknown, depth: number): string {
  if (!isObject(schema) || depth > DEEPEST) return 'unknown'
  if (Array.isArray(schema.enum)) return union((schema.enum as unknown[]).map(literal))
  if ('const' in schema) return literal(schema.const)
  const choice = schema.anyOf ?? schema.oneOf
  if (Array.isArray(choice))
    return union((choice as unknown[]).map((one) => typeOf(one, depth + 1)))
  const { type } = schema
  if (Array.isArray(type)) {
    return union((type as unknown[]).map((one) => typed(String(one), schema, depth)))
  }
  return typeof type === 'string' ? typed(type, schema, depth) : 'unknown'
}

/**
 * The TypeScript type of a JSON Schema, as text: objects, arrays, scalars, enums and unions. What
 * it cannot say, a reference or a schema past a fixed depth, is unknown. Every name and value from
 * the schema is written as a JSON string, so text from a server cannot leave its place.
 */
export function schemaType(schema: unknown): string {
  return typeOf(schema, 0)
}
