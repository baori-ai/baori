import type { Infer } from '../steps/types.js'
import { registerFake } from './registry.js'

type Known<T> = [T] extends [never] ? unknown : T

/** A class whose output a fake answers with. */
type WithOutput = new () => { readonly output: unknown }

type OutputOf<C extends WithOutput> = Known<Infer<InstanceType<C>['output']>>

type InputOf<C> = C extends new () => { readonly input: infer S } ? Known<Infer<S>> : unknown

/** What a fake of a class answers: a value typed from its output, or a function of its input. */
export type Fake<C extends WithOutput> = OutputOf<C> | ((input: InputOf<C>) => OutputOf<C>)

/** Fakes an AI step by its class. */
export const AI = {
  fake<C extends WithOutput>(cls: C, answer: Fake<C>): void {
    registerFake('ai', cls, answer)
  },
} as const

/** Fakes a tool by its class. An answer of undefined means found nothing, and no body runs. */
export const Tool = {
  fake<C extends WithOutput>(cls: C, answer: Fake<C> | undefined): void {
    registerFake('tool', cls, answer)
  },
} as const

/**
 * Fakes an agent's output by its class. The guard still walks a sub-agent's steps, so its tools run
 * on their fakes, its approvals pause and its AI steps need their own AI.fake.
 */
export const Agent = {
  fake<C extends WithOutput>(cls: C, answer: Fake<C>): void {
    registerFake('agent', cls, answer)
  },
} as const
