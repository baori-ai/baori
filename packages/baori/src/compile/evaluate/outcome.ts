import type { Impurity } from '../../errors/flow.js'

/** What evaluating one mapping, condition, show or message records. */
export interface Evaluation {
  readonly reads: readonly string[]
  readonly fields: Readonly<Record<string, string>>
  readonly keys: readonly string[]
  readonly source: string
}

/** Why an evaluation failed. */
export type Problem = Impurity | 'denied'

/** An evaluation, or the reason it failed. */
export type Outcome = Evaluation | { readonly problem: Problem }

/** Every outcome of one compile, by slot reference. */
export type Outcomes = ReadonlyMap<string, Outcome>
