import type { Notification } from '../steps/Notification.js'
import type {
  EachCtx,
  Entries,
  EntriesCtx,
  Grow,
  Keyed,
  KeyOf,
  KnowledgeClass,
  MemoryClass,
  Optional,
  Recalled,
  ReduceCtx,
  Renamed,
  Searched,
  StepClass,
} from './context.js'
import { listOf, loopBody, type ToolSource } from './loop-body.js'
import { toCondition, type Fn } from './nodes.js'
import { OnFailed } from './OnFailed.js'
import { researchLine, type Researched, type ResearchParts } from './research.js'
import { EventVerbs } from './EventVerbs.js'

/** A class that can be an approval line. */
type ApprovalClass = Keyed & (new () => { readonly approvers: readonly string[] })

/** The flow builder: each verb appends a line, each modifier amends the line before. */
export class Flow<C, L extends string> extends EventVerbs<C, Flow<C, never>> {
  /** A step: a tool, an AI step, a code step or a sub-agent. */
  step<S extends StepClass>(cls: S): Flow<Grow<C, S>, KeyOf<S>> {
    return this.addLine({ kind: 'step', target: cls }).retype()
  }

  /** Reads the memory's record about the subject .about() names; the defaults when nothing is kept. */
  recall<M extends MemoryClass>(cls: M): Flow<Recalled<C, M>, KeyOf<M>> {
    return this.addLine({ kind: 'memory', verb: 'recall', target: cls }).retype()
  }

  /** Writes the fields .with() gives, merged into the record; it returns nothing. */
  remember(cls: MemoryClass): Flow<C, never> {
    return this.addLine({ kind: 'memory', verb: 'remember', target: cls }).retype()
  }

  /** Removes the record about the subject. */
  forget(cls: MemoryClass): Flow<C, never> {
    return this.addLine({ kind: 'memory', verb: 'forget', target: cls }).retype()
  }

  /** Searches the knowledge set for the question .for() gives; the passages land under its key. */
  search<K extends KnowledgeClass>(cls: K): Flow<Searched<C, K>, KeyOf<K>> {
    return this.addLine({ kind: 'knowledge', verb: 'search', target: cls }).retype()
  }

  /** Steps that run at the same time; entries are built with step(...). */
  parallel<const E extends Entries<C>>(id: string, entries: E): Flow<C & EntriesCtx<E>, never> {
    const nodes = entries.map((entry, index) => entry.toNode(index + 1))
    return this.addLine({ kind: 'parallel', id, entries: nodes }).retype()
  }

  /**
   * For each item of the list: the same steps over every item, each item its own result and no item looking at
   * another, so items may run in lanes. The inner steps read the item as c.item; the key holds every item's
   * entries in the order of the list. The list may be a connector read tool, tool('shop/list-orders'): the guard
   * reads it page by page and keeps the bookmark, so the flow never sees a page.
   */
  each<const K extends string, I, const E extends Entries>(
    id: K,
    list: ((c: C) => readonly I[]) | ToolSource,
    body: (item: I) => E,
  ): Flow<EachCtx<C, K, E>, K> {
    const entries = loopBody(id, 'each', body)
    return this.addLine({ kind: 'each', id, ...listOf(list), entries }).retype()
  }

  /**
   * Go through the list, carrying something along: in order, one item at a time. The inner steps read the item
   * as c.item and the value the item before left as c.carried; an item's last line gives the next carried value,
   * and the key holds the value the last item left.
   */
  // eslint-disable-next-line max-params -- the design's shape: the id, the list, the start and the body
  reduce<const K extends string, I, A>(
    id: K,
    list: ((c: C) => readonly I[]) | ToolSource,
    start: A,
    body: (item: I, carried: A) => Entries,
  ): Flow<ReduceCtx<C, K, A>, K> {
    const entries = loopBody(id, 'reduce', body)
    return this.addLine({ kind: 'reduce', id, ...listOf(list), start, entries }).retype()
  }

  /**
   * Research in rounds of fan-out and join: split turns the question into small questions, branch answers each in
   * lanes under its deadline, and join answers or asks another round. A failed or late branch leaves a named gap;
   * the caps end it. The key holds { answer, gaps, rounds }.
   */
  research<const K extends string>(
    id: K,
    parts: ResearchParts<C>,
  ): Flow<C & Readonly<Record<K, Researched>>, K> {
    return this.addLine(researchLine(id, parts)).retype()
  }

  /** The item field that names each item of the each line before, in its results, checkpoint and action id. */
  keyedBy(field: string): this {
    return this.amend('keyedBy', { itemKey: field })
  }

  /** Continue only when the condition holds; a label may come first. */
  stopUnless(condition: (c: C) => unknown): Flow<C, never>
  stopUnless(label: string, condition: (c: C) => unknown): Flow<C, never>
  stopUnless(first: string | Fn, second?: Fn): Flow<C, never> {
    return this.addLine({ kind: 'gate', condition: toCondition(first, second) }).retype()
  }

  /** A person decides; the shown values land under the approval's key. */
  approval<A extends ApprovalClass>(cls: A): Flow<Grow<C, A>, KeyOf<A>> {
    return this.addLine({ kind: 'approval', target: cls }).retype()
  }

  /** Tells people what happened. */
  notify(cls: new () => Notification): Flow<C, never> {
    return this.addLine({ kind: 'notify', target: cls }).retype()
  }

  /** The agent's output, when it cannot be wired by name. */
  output(map: (c: C) => object): this {
    return this.finish({ output: map })
  }

  /** What happens when a step fails and nothing on its line catches it. */
  onFailed(): OnFailed<this> {
    return new OnFailed((action) => this.finish({ onFailed: action }))
  }

  /** Names the line before: its id and its key. */
  as<const K extends string>(id: K): Flow<Renamed<C, L, K>, K> {
    return this.amend('as', { id, renamed: true }).retype()
  }

  /** The explicit input mapping of the line before. */
  with(map: (c: C) => object): this {
    return this.amend('with', { map })
  }

  /** A failure of the line before gives undefined and the flow goes on. */
  optional(): Flow<Optional<C, L>, L> {
    return this.amend('optional', { optional: true }).retype()
  }
}
