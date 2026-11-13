import type { FlowNode } from '../flow/nodes.js'
import { pascalCase } from '../names.js'

/**
 * The key of a memory or knowledge line, from the class key: a recall or a search puts its answer
 * under it, while remember and forget add none and are named after their verb, as rememberNotes.
 */
export function storeKey(node: FlowNode, own: string): string {
  const verb = node.verb ?? 'recall'
  const keyed = verb === 'recall' || verb === 'search'
  return node.id ?? (keyed ? own : `${verb}${pascalCase(own)}`)
}
