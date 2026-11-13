import { aboutUntrusted } from '../../errors/memory/lines.js'
import type { Where } from '../../errors/where.js'
import { propertiesOf, rootOf, type JsonSchema } from '../scope.js'

const branches = ['anyOf', 'oneOf', 'allOf'] as const

/** Whether a node or anything inside it is untrusted, or cannot be followed. */
function holdsUntrusted(node: JsonSchema | undefined): boolean {
  if (node === undefined) return false
  if (node.untrusted === true || '$ref' in node) return true
  const inner = [
    ...Object.values(propertiesOf(node)),
    ...(typeof node.items === 'object' && node.items !== null ? [node.items as JsonSchema] : []),
    ...branches.flatMap((branch) => (node[branch] as JsonSchema[] | undefined) ?? []),
  ]
  return inner.some(holdsUntrusted)
}

/** Whether an input path reads an untrusted value: on its way down, or anywhere under it. */
export function readsUntrusted(input: JsonSchema, path: string): boolean {
  if (rootOf(path) !== 'input') return false
  let node: JsonSchema | undefined = input
  for (const part of path.split('.').slice(1)) {
    if (node.untrusted === true || '$ref' in node) return true
    node = propertiesOf(node)[part]
    if (node === undefined) return false
  }
  return holdsUntrusted(node)
}

/** Ruling B: only trusted values may name the subject; refuses an .about() that reads anything else. */
export function checkAboutTrust(where: Where, reads: readonly string[], input: JsonSchema): void {
  const untrusted = reads.find((path) => readsUntrusted(input, path))
  if (untrusted !== undefined) throw aboutUntrusted(where, untrusted)
}
