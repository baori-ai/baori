import type { Plan } from '@baori/contract'
import { explainSteps } from '@baori/contract/explain'

import { NO_TITLE } from './words.js'

export type Sentences = ReadonlyMap<string, string>

/** The sentences of a plan by step, from the one function the CLI uses too, with the plain marker for none. */
export const sentencesOf = (plan: Plan): Sentences =>
  new Map(explainSteps(plan).map(({ path, title }) => [path, title ?? NO_TITLE]))
