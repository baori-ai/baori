import type { StepClass } from './context.js'
import { duration, type Unit } from './durations.js'
import {
  amended,
  toCondition,
  type FlowNode,
  type FlowRecord,
  type Fn,
  type Modifier,
  type Otherwise,
  type Patch,
} from './nodes.js'

/** The recorded lines and the modifiers every line kind shares. Nothing here runs. */
export class FlowCore<C> {
  private nodes: readonly FlowNode[] = []
  private result: Fn | undefined = undefined
  private failure: Otherwise | undefined = undefined

  /** The flow as data, for the compiler. */
  record(): FlowRecord {
    return { nodes: this.nodes, output: this.result, onFailed: this.failure }
  }

  /** The sentence the living view shows for the line before. */
  title(sentence: string): this {
    return this.amend('title', { title: sentence })
  }

  /** Runs the line before only when the condition holds; a label may come first. */
  when(condition: (c: C) => unknown): this
  when(label: string, condition: (c: C) => unknown): this
  when(first: string | Fn, second?: Fn): this {
    return this.amend('when', { condition: toCondition(first, second) })
  }

  /** How many times the step on the line before is tried. */
  tries(count: number): this {
    return this.amend('tries', { tries: count })
  }

  /** When the step fails, run the fallback under its key, or hand over. */
  orUse(fallback: StepClass | Otherwise): this {
    if (typeof fallback === 'function') return this.amend('orUse', { fallback })
    return this.amend('orUse', { otherwise: fallback })
  }

  /** When the step fails, go on with undefined. */
  orContinue(): this {
    return this.amend('orContinue', { optional: true })
  }

  /** When the line does not resolve, stop with a reason, which the run's outcome holds. */
  orStop(reason: string): this {
    return this.amend('orStop', { otherwise: { action: 'stop', reason } })
  }

  /** When the line does not resolve, stop and tell a team, once, that the run is theirs. */
  orHandOver(team: string): this {
    return this.amend('orHandOver', { otherwise: { action: 'handover', to: team } })
  }

  /** How long the approval, or the ticket of the slow tool, on the line before waits. */
  within(amount: number, unit: Unit): this {
    return this.amend('within', { within: duration(amount, unit) })
  }

  /** How long the line before waits before it starts. */
  after(amount: number, unit: Unit): this {
    return this.amend('after', { after: duration(amount, unit) })
  }

  /** When the approver is reminded. */
  remindAfter(amount: number, unit: Unit): this {
    return this.amend('remindAfter', { remindAfter: duration(amount, unit) })
  }

  /** When the approval goes to the escalation approvers. */
  escalateAfter(amount: number, unit: Unit): this {
    return this.amend('escalateAfter', { escalateAfter: duration(amount, unit) })
  }

  /** Who the memory or knowledge line before is about: an id the guard trusts, never free text. */
  about(subject: (c: C) => unknown): this {
    return this.amend('about', { about: subject })
  }

  /** Number fields the remember line before counts up by one. */
  increment(...fields: readonly string[]): this {
    return this.amend('increment', { increment: fields })
  }

  /** List fields the remember line before appends its .with values to, up to the shape's maximum. */
  append(...fields: readonly string[]): this {
    return this.amend('append', { appendTo: fields })
  }

  /** The question the search line before looks up. */
  for(question: (c: C) => unknown): this {
    return this.amend('for', { question })
  }

  protected addLine(node: Omit<FlowNode, 'line'>): this {
    this.nodes = [...this.nodes, { ...node, line: this.nodes.length + 1 }]
    return this
  }

  protected amend(modifier: Modifier, patch: Patch): this {
    const last = this.nodes[this.nodes.length - 1]
    this.nodes = [...this.nodes.slice(0, -1), amended(last, modifier, patch)]
    return this
  }

  protected finish(patch: { readonly output?: Fn; readonly onFailed?: Otherwise }): this {
    this.result = patch.output ?? this.result
    this.failure = patch.onFailed ?? this.failure
    return this
  }

  // eslint-disable-next-line @typescript-eslint/no-unnecessary-type-parameters -- type grows
  protected retype<T>(): T {
    return this as unknown as T
  }
}
