import type { Fields } from '../../messages.js'
import { Stated } from '../failures.js'
import type { AgentSlot, PathIndex, StepSlot } from '../path-index.js'
import { problemOf } from '../../../compile/evaluate/purity.js'
import { readOver, type Reading } from '../reading.js'

function refused(sentence: string): Stated {
  return new Stated(sentence, false)
}

function checkAgent(index: PathIndex, body: Fields): void {
  if (body.agent !== index.agent) {
    throw refused(`This worker runs ${index.agent}, and the request names ${String(body.agent)}.`)
  }
}

/** The path a request names, as text. */
const pathIn = (body: Fields): string => (typeof body.path === 'string' ? body.path : '')

/** The step a request names, or a stated failure saying what was wrong. */
export function stepOf(index: PathIndex, body: Fields): StepSlot {
  checkAgent(index, body)
  const slot = index.steps.get(pathIn(body))
  if (slot === undefined) throw refused(`${index.agent} has no step at ${String(body.path)}.`)
  return slot
}

/** The agent a request names, the top one under an empty path. */
export function agentOf(index: PathIndex, body: Fields): AgentSlot {
  checkAgent(index, body)
  const slot = index.agents.get(pathIn(body))
  if (slot === undefined) throw refused(`${index.agent} has no agent at ${String(body.path)}.`)
  return slot
}

/** The context a request carries, or a stated failure when it has none. */
export function contextOf(body: Fields): object {
  const { context, path } = body
  if (typeof context !== 'object' || context === null) {
    throw refused(`The request for ${String(path)} has no context.`)
  }
  return context
}

const reached: Readonly<Record<string, string>> = {
  clock: 'the clock',
  random: 'random numbers',
  environment: 'the environment',
  filesystem: 'the filesystem',
  denied: 'something it is denied',
}

/** A mapping, condition, show or message that did not come to a value. No body ran, so no retry helps. */
export function pureFailure(path: string, error: unknown): Stated {
  const problem = problemOf(error)
  const what = reached[problem]
  const said = what === undefined ? 'threw' : `reached ${what}, which only a tool body may`
  return refused(`The code of ${path} ${said}.`)
}

/** Runs a pure function of the context, a failure stated. */
export function readPure(path: string, fn: (c: never) => unknown, context: object): Reading {
  try {
    return readOver(fn, context)
  } catch (error) {
    throw pureFailure(path, error)
  }
}

/** The fields of a reading: what it read, the input it gave, and whether the reads may be incomplete. */
export function readingFields(reading: Reading, withInput: boolean): Fields {
  return {
    input: withInput ? reading.value : undefined,
    reads: reading.reads.length > 0 ? reading.reads : undefined,
    readsPartial: reading.partial ? true : undefined,
  }
}
