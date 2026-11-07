import { laterKey, siblingRead, unknownKey } from '../errors/wiring.js'
import type { Where } from '../errors/where.js'
import { rootOf, type Scope } from './scope.js'

/** Refuses a read of a sibling in a parallel group, of a key that comes later or that no line has. */
export function checkReads(where: Where, reads: readonly string[], scope: Scope): void {
  for (const path of reads) {
    const root = rootOf(path)
    if (root === 'input' || root === 'actor' || scope.keys.has(root)) continue
    const group = scope.siblings?.get(root)
    if (group !== undefined) throw siblingRead(where, path, group)
    throw scope.flowKeys.has(root) ? laterKey(where, path) : unknownKey(where, path)
  }
}
