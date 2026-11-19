import { loopValueAtBuild } from '../errors/loops/loops.js'
import { Tool } from '../steps/Tool.js'
import type { Entries } from './context.js'
import type { Fn, FlowNode } from './nodes.js'

/** A tool class a loop reads its items from, page by page. */
export type ToolSource = new () => Tool

/** A loop's list as its line keeps it: a mapping, or a tool read page by page. */
export function listOf(list: Fn | ToolSource): { list: Fn } | { source: ToolSource } {
  return list.prototype instanceof Tool ? { source: list as ToolSource } : { list: list as Fn }
}

/** A stand-in for the item or the carried value while the flow is recorded: touching it stops the build. */
function standIn(id: string, kind: 'each' | 'reduce', name: 'item' | 'carried'): never {
  const refuse = (): never => {
    throw loopValueAtBuild(id, kind, name)
  }
  return new Proxy(
    {},
    { get: refuse, has: refuse, ownKeys: refuse, getOwnPropertyDescriptor: refuse, apply: refuse },
  ) as never
}

/** The inner lines of a loop, recorded once; the item and the carried value are read in mappings, as c.item. */
export function loopBody(
  id: string,
  kind: 'each' | 'reduce',
  body: (item: never, carried: never) => Entries,
): FlowNode[] {
  const entries = body(standIn(id, kind, 'item'), standIn(id, kind, 'carried'))
  return entries.map((entry, index) => entry.toNode(index + 1))
}
