import safeRegex from 'safe-regex2'

/** The most bytes a schema from outside the repo may take as JSON before it is compiled (RL-c433): 64 KiB. */
export const OUTSIDE_SCHEMA_MAX_BYTES = 65_536

/** The deepest an outside schema may nest objects and arrays before it is compiled (RL-c433). */
export const OUTSIDE_SCHEMA_MAX_DEPTH = 32

/** Which cap an outside schema went over. */
export type OutsideLimit = 'size' | 'depth'

/** Why an outside schema is not compiled: the cap it went over, as a sentence part naming the cap. */
export interface OutsideRefusal {
  readonly limit: OutsideLimit
  readonly reason: string
}

/** An outside schema with each pattern safe-regex2 flags taken out, and those patterns in the order found. */
export interface UnsafePatterns {
  readonly schema: unknown
  readonly patterns: readonly string[]
}

const depthRefusal: OutsideRefusal = {
  limit: 'depth',
  reason: `it nests deeper than ${String(OUTSIDE_SCHEMA_MAX_DEPTH)} levels`,
}

/** Walks the schema without recursion, so a deep schema is refused by the cap and never by stack exhaustion. */
function tooDeep(schema: unknown): boolean {
  const stack: [unknown, number][] = [[schema, 0]]
  for (let next = stack.pop(); next !== undefined; next = stack.pop()) {
    const [node, depth] = next
    if (typeof node !== 'object' || node === null) continue
    if (depth > OUTSIDE_SCHEMA_MAX_DEPTH) return true
    for (const value of Object.values(node)) stack.push([value, depth + 1])
  }
  return false
}

/**
 * Checks a schema from outside the repo, such as an MCP tool's, an API description's or a recorded shape, before it
 * is compiled: within the nesting depth cap and within the byte cap. The answer is the cap result itself, never a
 * timing, so the check cannot hang the process. Patterns are judged by withoutUnsafePatterns, which keeps the schema.
 */
export function outsideSchemaRefusal(schema: unknown): OutsideRefusal | undefined {
  if (tooDeep(schema)) return depthRefusal
  const bytes = new TextEncoder().encode(JSON.stringify(schema)).length
  if (bytes > OUTSIDE_SCHEMA_MAX_BYTES) {
    return {
      limit: 'size',
      reason: `it is ${String(bytes)} bytes, over the ${String(OUTSIDE_SCHEMA_MAX_BYTES)} byte cap`,
    }
  }
  return undefined
}

/** Keywords whose value is data, not a schema, so a `pattern` key inside them is never a keyword. */
const dataKeywords = new Set(['const', 'enum', 'default', 'examples'])

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** The patternProperties entries whose keys safe-regex2 accepts, each value stripped too. */
function keptKeys(keyed: Record<string, unknown>, found: string[]): [string, unknown][] {
  return Object.entries(keyed).flatMap(([key, value]): [string, unknown][] => {
    if (safeRegex(key)) return [[key, strip(value, found)]]
    found.push(key)
    return []
  })
}

/** One keyword of a schema object as the entries to keep: none for a flagged pattern. */
function keyword(key: string, value: unknown, found: string[]): [string, unknown][] {
  if (dataKeywords.has(key)) return [[key, value]]
  if (key === 'pattern' && typeof value === 'string' && !safeRegex(value)) {
    found.push(value)
    return []
  }
  if (key !== 'patternProperties' || !isRecord(value)) return [[key, strip(value, found)]]
  const kept = keptKeys(value, found)
  return kept.length === 0 ? [] : [[key, Object.fromEntries(kept)]]
}

/** A copy of one schema node without the patterns safe-regex2 flags. */
function strip(node: unknown, found: string[]): unknown {
  if (Array.isArray(node)) return node.map((value) => strip(value, found))
  if (!isRecord(node)) return node
  const keyed = node.patternProperties
  const keyDropped = isRecord(keyed) && Object.keys(keyed).some((key) => !safeRegex(key))
  return Object.fromEntries(
    Object.entries(node)
      .filter(([key]) => !(keyDropped && key === 'additionalProperties'))
      .flatMap(([key, value]) => keyword(key, value, found)),
  )
}

/**
 * The outside schema with every `pattern` and `patternProperties` key that safe-regex2 does not accept taken out,
 * and those patterns, so the schema is compiled and checked with only those patterns unenforced (RL-c433,
 * D-01M7J7YYSCJX7DBZTGQPEZXW1P). A dropped patternProperties key also drops its object's additionalProperties,
 * since which properties it covered can no longer be told. Call it on a schema outsideSchemaRefusal accepted, so
 * the walk stays within the depth cap. The same schema object comes back when nothing is flagged.
 */
export function withoutUnsafePatterns(schema: unknown): UnsafePatterns {
  const found: string[] = []
  const stripped = strip(schema, found)
  if (found.length === 0) return { schema, patterns: [] }
  return { schema: stripped, patterns: [...new Set(found)] }
}
