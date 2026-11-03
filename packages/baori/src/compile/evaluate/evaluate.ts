import type { Outcome } from './outcome.js'
import { record } from './proxy.js'
import { problemOf, sealGlobals } from './purity.js'

/** Evaluates one function with the clock, random numbers and the environment sealed. */
export function evaluate(fn: (c: unknown) => unknown): Outcome {
  const unseal = sealGlobals()
  try {
    return record(fn)
  } catch (error) {
    return { problem: problemOf(error) }
  } finally {
    unseal()
  }
}
