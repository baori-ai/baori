import { Flow } from '../flow/Flow.js'
import type { EventClass, WaitForOptions } from '../flow/EventVerbs.js'
import type {
  Entries,
  EntriesCtx,
  Grow,
  KeyOf,
  KnowledgeClass,
  MemoryClass,
  Recalled,
  Searched,
  Start,
  StepClass,
} from '../flow/context.js'
import type { FlowCore } from '../flow/FlowCore.js'
import { camelCase, sentenceCase } from '../names.js'
import type { Schema } from './types.js'

/** A class that can be an approval line, as Flow.approval takes it. */
type ApprovalClass = Parameters<Flow<never, never>['approval']>[0]

/** What flow() returns: the recorded flow, whatever the context has grown to. */
export type AgentFlow = Pick<FlowCore<never>, 'record'>

/** An agent: its input, its output and the flow that reads like a paragraph. */
export class Agent {
  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  readonly input: Schema | undefined = undefined
  readonly output: Schema | undefined = undefined

  /** The flow; the default has no steps, so the build asks for one. */
  flow(): AgentFlow {
    return new Flow()
  }

  /** Starts the flow with a step. */
  step<S extends StepClass>(cls: S): Flow<Grow<Start<this>, S>, KeyOf<S>> {
    return new Flow<Start<this>, never>().step(cls)
  }

  /** Starts the flow with an approval: a person decides first. */
  approval<A extends ApprovalClass>(cls: A): Flow<Grow<Start<this>, A>, KeyOf<A>> {
    return new Flow<Start<this>, never>().approval(cls)
  }

  /** Starts the flow with a recall. */
  recall<M extends MemoryClass>(cls: M): Flow<Recalled<Start<this>, M>, KeyOf<M>> {
    return new Flow<Start<this>, never>().recall(cls)
  }

  /** Starts the flow with a search. */
  search<K extends KnowledgeClass>(cls: K): Flow<Searched<Start<this>, K>, KeyOf<K>> {
    return new Flow<Start<this>, never>().search(cls)
  }

  /** Starts the flow by waiting for an event. */
  waitFor(event: EventClass, options: WaitForOptions): Flow<Start<this>, never> {
    return new Flow<Start<this>, never>().waitFor(event, options)
  }

  /** Starts the flow with a parallel group. */
  parallel<const E extends Entries<Start<this>>>(
    id: string,
    entries: E,
  ): Flow<Start<this> & EntriesCtx<E>, never> {
    return new Flow<Start<this>, never>().parallel(id, entries)
  }
}
