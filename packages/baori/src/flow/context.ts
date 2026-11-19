import type { Actor, Passage } from '@baori/contract'

import type { Knowledge } from '../knowledge/Knowledge.js'
import type { Memory } from '../memory/Memory.js'
import type { Agent } from '../steps/Agent.js'
import type { AiStep } from '../steps/AiStep.js'
import type { Approval } from '../steps/Approval.js'
import type { CodeStep } from '../steps/CodeStep.js'
import type { Tool } from '../steps/Tool.js'
import type { Infer } from '../steps/types.js'
import type { Entry } from './Entry.js'

/** A class that can be a step line. */
export type StepClass = new () => Tool | AiStep | CodeStep | Agent

/** A class with a key. */
export type Keyed = new () => { readonly key: string }

type Literal<K> = K extends string ? (string extends K ? never : K) : never

/** The key a class declares as a literal; a key typed string adds nothing to the context. */
export type KeyOf<S extends Keyed> = Literal<InstanceType<S>['key']>

type Single<T, K extends keyof T = keyof T> = K extends keyof T
  ? [keyof T] extends [K]
    ? T[K]
    : T
  : never

type Unwrapped<T> = T extends object ? Single<T> : T

type Shown<I extends Approval> =
  NonNullable<I['show']> extends (c: never) => infer R ? R & { readonly approved: boolean } : never

/** What a step puts under its key: one-field AI and code outputs are unwrapped. */
export type OutOf<I> = I extends Approval
  ? Shown<I>
  : I extends Tool
    ? Infer<I['output']>
    : I extends AiStep
      ? Unwrapped<Infer<I['output']>>
      : I extends Agent
        ? Infer<I['output']>
        : I extends CodeStep
          ? Unwrapped<Infer<I['output']>>
          : never

/** The context after a line: the line's key holds its output. */
export type Grow<C, S extends Keyed> = C & Readonly<Record<KeyOf<S>, OutOf<InstanceType<S>>>>

/** A class that can be a memory line. */
export type MemoryClass = new () => Memory

/** A class that can be a search line. */
export type KnowledgeClass = new () => Knowledge

/** The context after a recall: the memory's key holds the record, the shape's defaults filled in. */
export type Recalled<C, M extends MemoryClass> = C &
  Readonly<Record<KeyOf<M>, Infer<InstanceType<M>['shape']>>>

/** The context after a search: the set's key holds the passages found, each untrusted. */
export type Searched<C, K extends KnowledgeClass> = C &
  Readonly<Record<KeyOf<K>, readonly Passage[]>>

/** The context the first line sees. */
export interface Start<A extends Agent> {
  readonly input: Infer<A['input']>
  /** Who started the run, decided by the guard: a named key, a schedule, no key, or the dev key. */
  readonly actor: Readonly<Actor>
}

type ValueAt<C, L extends string> = C extends Readonly<Record<L, infer V>> ? V : never

/** The context after .optional(): the last key may be undefined. */
export type Optional<C, L extends string> = [L] extends [never]
  ? C
  : Omit<C, L> & Readonly<Record<L, ValueAt<C, L> | undefined>>

/** The context after .as(name): the last key moves to the new name. */
export type Renamed<C, L extends string, K extends string> = [L] extends [never]
  ? C
  : Omit<C, L> & Readonly<Record<K, ValueAt<C, L>>>

/** The entries of a parallel group. */
export type Entries<C = never> = readonly Entry<string, unknown, C>[]

type EntryKey<P> = P extends Entry<infer K, unknown, never> ? K : never
type EntryOut<P> = P extends Entry<string, infer O, never> ? O : never

/** The context after a parallel group: every entry's key. */
export type EntriesCtx<E extends Entries> = {
  readonly [P in E[number] as EntryKey<P>]: EntryOut<P>
}

/** What a loop's inner mappings read beside the context before the loop: c.item, and a reduce's c.carried. */
export interface LoopCtx<I, A = never> {
  readonly item: I
  readonly carried: A
}

/** The context after an each loop: its key holds every item's entries, in the order of the list. */
export type EachCtx<C, K extends string, E extends Entries> = C &
  Readonly<Record<K, readonly EntriesCtx<E>[]>>

/** The context after a reduce loop: its key holds the carried value the last item left. */
export type ReduceCtx<C, K extends string, A> = C & Readonly<Record<K, A>>
