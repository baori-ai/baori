import { createHash } from 'node:crypto'

const escaped = (char: string): string => `\\u${char.charCodeAt(0).toString(16).padStart(4, '0')}`

const text = (value: unknown): string =>
  JSON.stringify(value).replace(/[<>&\p{Zl}\p{Zp}]/gu, escaped)

/**
 * The canonical JSON of a value: object keys sorted at every level, no spaces, and the same
 * escapes the guard's digest writes, so one value always gives the same bytes.
 */
export function canonicalJson(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(canonicalJson).join(',')}]`
  if (value === null || typeof value !== 'object') return text(value)
  const fields = Object.entries(value)
    .filter(([, field]) => field !== undefined)
    .sort(([a], [b]) => (a < b ? -1 : Number(a > b)))
    .map(([key, field]) => `${text(key)}:${canonicalJson(field)}`)
  return `{${fields.join(',')}}`
}

/** The sha256 of a value's canonical JSON, written as sha256:<hex>. */
export function digestOf(value: unknown): string {
  return `sha256:${createHash('sha256').update(canonicalJson(value)).digest('hex')}`
}

/** What a tool's hash is taken over: the server's own name, its description and its schemas. */
export interface HashedTool {
  readonly name: string
  readonly description: string
  readonly input: object
  readonly output?: object
}

/** The hash of one tool. A change to its name, its description or either schema changes it. */
export function toolHash({ name, description, input, output }: HashedTool): string {
  return digestOf({ name, description, input, output })
}
