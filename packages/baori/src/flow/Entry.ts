import type { StepClass } from './context.js'
import { amended, type FlowNode } from './nodes.js'

/** One entry of a parallel group, with the modifiers an entry takes. */
export class Entry<K extends string, O, R = unknown> {
  declare readonly shape: { readonly key: K; readonly out: O; readonly reads: (c: R) => void }
  private readonly node: FlowNode

  constructor(source: StepClass | FlowNode) {
    this.node = typeof source === 'function' ? { kind: 'step', line: 0, target: source } : source
  }

  /** A failure gives undefined and the flow goes on. */
  optional(): Entry<K, O | undefined, R> {
    return new Entry<K, O | undefined, R>(amended(this.node, 'optional', { optional: true }))
  }

  /** The explicit input mapping. */
  with<N>(map: (c: N) => object): Entry<K, O, N> {
    return new Entry<K, O, N>(amended(this.node, 'with', { map }))
  }

  /** The sentence the living view shows for this entry. */
  title(sentence: string): Entry<K, O, R> {
    return new Entry<K, O, R>(amended(this.node, 'title', { title: sentence }))
  }

  /** The entry as a line of the group. */
  toNode(line: number): FlowNode {
    return { ...this.node, line }
  }
}
