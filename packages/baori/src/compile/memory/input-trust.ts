import type { JsonSchema } from '../scope.js'

const plainTypes = ['number', 'integer', 'boolean', 'null']
const branches = ['anyOf', 'oneOf', 'allOf'] as const
const inside = ['items', 'additionalProperties'] as const

const isObject = (value: unknown): value is JsonSchema =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const idFormats = ['uuid', 'guid', 'cuid', 'cuid2', 'ulid', 'nanoid', 'ksuid', 'xid']
const loosePattern = /(^|[^\\])\.|\\[SWDstnrfv ]|\[\^| /u

/** Whether a pattern splits into alternatives at its top level, outside any group or class. */
function alternatesAtTop(pattern: string): boolean {
  let depth = 0
  let inClass = false
  for (let at = 0; at < pattern.length; at += 1) {
    const char = pattern[at]
    if (char === '\\') at += 1
    else if (inClass) inClass = char !== ']'
    else if (char === '[') inClass = true
    else if (char === '(') depth += 1
    else if (char === ')') depth -= 1
    else if (char === '|' && depth <= 0) return true
  }
  return false
}

/**
 * A pattern that holds text to an id: anchored at both ends, with no wildcard, negated class,
 * whitespace class, escaped space or top-level alternative.
 */
const holdsAnId = (pattern: unknown): boolean =>
  typeof pattern === 'string' &&
  pattern.startsWith('^') &&
  pattern.endsWith('$') &&
  !loosePattern.test(pattern) &&
  !alternatesAtTop(pattern)

/** Text held to an id: a declared id format whose pattern, if any, also holds an id, or an id pattern alone. */
const isIdText = (node: JsonSchema): boolean =>
  'format' in node
    ? idFormats.includes(String(node.format)) && (!('pattern' in node) || holdsAnId(node.pattern))
    : holdsAnId(node.pattern)

/** A value the caller cannot write freely: a number, a boolean, a fixed choice or an id. */
function isTrustedLeaf(node: JsonSchema): boolean {
  if ('enum' in node || 'const' in node) return true
  const types: unknown[] = Array.isArray(node.type) ? node.type : [node.type]
  if (types.every((type) => plainTypes.includes(String(type)))) return true
  return (
    isIdText(node) && types.every((type) => type === 'string' || plainTypes.includes(String(type)))
  )
}

const mapValues = (record: JsonSchema, trusted: boolean): Readonly<Record<string, JsonSchema>> =>
  Object.fromEntries(
    Object.entries(record).map(([key, value]) => [
      key,
      isObject(value) ? stamp(value, trusted) : value,
    ]),
  ) as Readonly<Record<string, JsonSchema>>

/** The schemas a node holds its values in, other than named properties, each stamped. */
function innerOf(node: JsonSchema, trusted: boolean): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const key of inside) {
    const value = node[key]
    if (isObject(value)) out[key] = stamp(value, trusted)
  }
  for (const branch of branches) {
    const list = node[branch]
    if (Array.isArray(list)) {
      out[branch] = list.map((entry: unknown) => (isObject(entry) ? stamp(entry, trusted) : entry))
    }
  }
  return out
}

const carriesUntrusted = (inner: Record<string, unknown>): boolean =>
  Object.values(inner)
    .flat()
    .some((entry) => isObject(entry) && entry.untrusted === true)

/**
 * One node with its trust stamped: a value not marked trusted that is free text, or of no declared
 * kind, carries untrusted: true, and so does a list, map or choice holding one. The trusted keyword
 * is spent here and never reaches the plan.
 */
function stamp(node: JsonSchema, inherited: boolean): JsonSchema {
  const trusted = inherited || node.trusted === true
  const out: Record<string, unknown> = Object.fromEntries(
    Object.entries(node).filter(([key]) => key !== 'trusted'),
  )
  if (isObject(node.properties)) out.properties = mapValues(node.properties, trusted)
  if (isObject(node.$defs)) out.$defs = mapValues(node.$defs, trusted)
  const inner = innerOf(node, trusted)
  Object.assign(out, inner)
  const container = isObject(node.properties) || Object.keys(inner).length > 0
  const untrusted = carriesUntrusted(inner) || (!container && !isTrustedLeaf(node))
  if (!trusted && untrusted) out.untrusted = true
  return out
}

/**
 * Ruling A, failing closed: every field of the run input is untrusted unless it is marked
 * .meta({ trusted: true }) or is an id, a number, a boolean or a fixed choice; loose text is free text.
 */
export function stampInputTrust(input: JsonSchema): JsonSchema {
  return stamp(input, false)
}
