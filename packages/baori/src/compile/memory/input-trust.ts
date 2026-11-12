import type { JsonSchema } from '../scope.js'

const fixed = ['format', 'pattern', 'enum', 'const']
const branches = ['anyOf', 'oneOf', 'allOf'] as const

const isObject = (value: unknown): value is JsonSchema =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const holdsText = (node: JsonSchema): boolean =>
  node.type === 'string' || (Array.isArray(node.type) && node.type.includes('string'))

const isFreeText = (node: JsonSchema): boolean =>
  holdsText(node) && !fixed.some((key) => key in node)

const mapValues = (record: JsonSchema, trusted: boolean): Readonly<Record<string, JsonSchema>> =>
  Object.fromEntries(
    Object.entries(record).map(([key, value]) => [
      key,
      isObject(value) ? stamp(value, trusted) : value,
    ]),
  ) as Readonly<Record<string, JsonSchema>>

/**
 * One node with its trust stamped: free text not marked trusted carries untrusted: true, and so
 * does a list or choice holding it. The trusted keyword is spent here and never reaches the plan.
 */
function stamp(node: JsonSchema, inherited: boolean): JsonSchema {
  const trusted = inherited || node.trusted === true
  const out: Record<string, unknown> = Object.fromEntries(
    Object.entries(node).filter(([key]) => key !== 'trusted'),
  )
  if (isObject(node.properties)) out.properties = mapValues(node.properties, trusted)
  if (isObject(node.$defs)) out.$defs = mapValues(node.$defs, trusted)
  if (isObject(node.items)) out.items = stamp(node.items, trusted)
  for (const branch of branches) {
    const list = node[branch]
    if (Array.isArray(list)) {
      out[branch] = list.map((entry: unknown) => (isObject(entry) ? stamp(entry, trusted) : entry))
    }
  }
  const lists = branches.map((branch) => out[branch]).filter((list) => Array.isArray(list))
  const inner: unknown[] = [out.items, ...(lists as unknown[][]).flat()]
  const carries = inner.some((entry) => isObject(entry) && entry.untrusted === true)
  if (!trusted && (isFreeText(node) || carries)) out.untrusted = true
  return out
}

/**
 * Ruling A: every free-text field of the run input is untrusted unless it is marked
 * .meta({ trusted: true }). Ids with a format or pattern, numbers and fixed choices stay trusted.
 */
export function stampInputTrust(input: JsonSchema): JsonSchema {
  return stamp(input, false)
}
