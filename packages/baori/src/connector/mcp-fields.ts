import { isObject } from '../connectors/openapi/schema.js'

function namesIn(schema: unknown, into: Set<string>): void {
  if (Array.isArray(schema)) {
    for (const part of schema) namesIn(part, into)
    return
  }
  if (!isObject(schema)) return
  for (const [key, value] of Object.entries(schema)) {
    if (key === 'properties' && isObject(value)) {
      for (const field of Object.keys(value)) into.add(field)
    }
    namesIn(value, into)
  }
}

/** Every field name the schemas of a tool hold, at any depth, sorted. */
export function fieldsOf(...schemas: readonly unknown[]): string[] {
  const names = new Set<string>()
  for (const schema of schemas) namesIn(schema, names)
  return [...names].sort()
}

const KEY_FIELDS = new Set([
  'authorization',
  'proxy-authorization',
  'cookie',
  'set-cookie',
  'x-api-key',
])

const KEY_TEXT: readonly (readonly [RegExp, string])[] = [
  [/\bBearer\s+[A-Za-z0-9._~+/=-]{8,}/u, 'a bearer token'],
  [/\b(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{8,}/u, 'a secret API key'],
  [/\bgh[opsu]_[A-Za-z0-9]{20,}/u, 'a GitHub token'],
  [/\bxox[abpr]-[A-Za-z0-9-]{8,}/u, 'a Slack token'],
]

function keyField(value: unknown): string | undefined {
  if (Array.isArray(value)) return value.map(keyField).find((found) => found !== undefined)
  if (!isObject(value)) return undefined
  for (const [key, inner] of Object.entries(value)) {
    if (KEY_FIELDS.has(key.toLowerCase())) return `the field ${key}`
    const found = keyField(inner)
    if (found !== undefined) return found
  }
  return undefined
}

/** What in a value looks like a key: a credential header field or key-shaped text, or nothing. */
export function keyShaped(value: unknown): string | undefined {
  const text = JSON.stringify(value)
  const shaped = KEY_TEXT.find(([pattern]) => pattern.test(text))
  return shaped?.[1] ?? keyField(value)
}
