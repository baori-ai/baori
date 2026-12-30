import type { Stub, StubWords } from '../project/stubs.js'

/** One class a make command writes: its templates and what a person adds to the agent after it. */
export interface ClassKind {
  readonly kind: string
  /** The folder of the kind under its module, such as steps. */
  readonly folder: string
  readonly stubs: readonly Stub[]
  /** What to do next, with the same words as a template. */
  readonly next: readonly string[]
}

/** The words of the class templates. */
export type ClassWords = StubWords &
  Readonly<Record<'name' | 'title' | 'key' | 'grant' | 'module', string>>
