import safeRegex from 'safe-regex2'

/** The most bytes a schema from outside the repo may take as JSON before it is compiled (RL-c433): 64 KiB. */
export const OUTSIDE_SCHEMA_MAX_BYTES = 65_536

/** The deepest an outside schema may nest objects and arrays before it is compiled (RL-c433). */
export const OUTSIDE_SCHEMA_MAX_DEPTH = 32

/** Which cap an outside schema went over. */
export type OutsideLimit = 'size' | 'depth' | 'pattern'

/** Why an outside schema is not compiled: the cap it went over, as a sentence part naming the cap. */
export interface OutsideRefusal {
  readonly limit: OutsideLimit
  readonly reason: string
}

const depthRefusal: OutsideRefusal = {
  limit: 'depth',
  reason: `it nests deeper than ${String(OUTSIDE_SCHEMA_MAX_DEPTH)} levels`,
}

/** The patterns a schema node gives: a pattern keyword's text and the keys of patternProperties. */
function patternsOf(node: Record<string, unknown>): string[] {
  const found: string[] = []
  if (typeof node.pattern === 'string') found.push(node.pattern)
  const keyed = node.patternProperties
  if (typeof keyed === 'object' && keyed !== null) found.push(...Object.keys(keyed))
  return found
}

/** Walks the schema without recursion, so a deep schema is refused by the cap and never by stack exhaustion. */
function walk(schema: unknown): OutsideRefusal | undefined {
  const stack: [unknown, number][] = [[schema, 0]]
  for (let next = stack.pop(); next !== undefined; next = stack.pop()) {
    const [node, depth] = next
    if (typeof node !== 'object' || node === null) continue
    if (depth > OUTSIDE_SCHEMA_MAX_DEPTH) return depthRefusal
    const values = Array.isArray(node) ? (node as unknown[]) : Object.values(node)
    const unsafe = Array.isArray(node)
      ? undefined
      : patternsOf(node as Record<string, unknown>).find((pattern) => !safeRegex(pattern))
    if (unsafe !== undefined) {
      return {
        limit: 'pattern',
        reason: `its pattern ${JSON.stringify(unsafe)} is not linear-time safe`,
      }
    }
    for (const value of values) stack.push([value, depth + 1])
  }
  return undefined
}

/**
 * Checks a schema from outside the repo, such as an MCP tool's, an API description's or a recorded shape, before it
 * is compiled: within the nesting depth cap, every pattern accepted by safe-regex2, and within the byte cap. The
 * answer is the cap result itself, never a timing, so the check cannot hang the process.
 */
export function outsideSchemaRefusal(schema: unknown): OutsideRefusal | undefined {
  const walked = walk(schema)
  if (walked !== undefined) return walked
  const bytes = new TextEncoder().encode(JSON.stringify(schema)).length
  if (bytes > OUTSIDE_SCHEMA_MAX_BYTES) {
    return {
      limit: 'size',
      reason: `it is ${String(bytes)} bytes, over the ${String(OUTSIDE_SCHEMA_MAX_BYTES)} byte cap`,
    }
  }
  return undefined
}
