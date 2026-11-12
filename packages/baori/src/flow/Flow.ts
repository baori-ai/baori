import type { Notification } from '../steps/Notification.js'
import type {
  Entries,
  EntriesCtx,
  Grow,
  Keyed,
  KeyOf,
  KnowledgeClass,
  MemoryClass,
  Optional,
  Recalled,
  Renamed,
  Searched,
  StepClass,
} from './context.js'
import { toCondition, type Fn } from './nodes.js'
import { OnFailed } from './OnFailed.js'
import { TimeVerbs } from './TimeVerbs.js'

/** A class that can be an approval line. */
type ApprovalClass = Keyed & (new () => { readonly approvers: readonly string[] })

/** The flow builder: each verb appends a line, each modifier amends the line before. */
export class Flow<C, L extends string> extends TimeVerbs<C, Flow<C, never>> {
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
