import { BuildError } from '../BuildError.js'
import { place, type Where } from '../where.js'

export function noFor(where: Where): BuildError {
  return new BuildError(
    'knowledge-no-for',
    `The search of ${where.cls} ${place(where)} has no question. Add .for((c) => c.input.question) ` +
      'to the line.',
  )
}

export function noSources(cls: string): BuildError {
  return new BuildError(
    'knowledge-no-sources',
    `${cls} names no source in from. Add from = 'knowledge/<folder>', or a list of folder(...) and ` +
      'source(...).',
  )
}

/** One source and the class its set gives everything in it. */
export interface Looser {
  readonly cls: string
  readonly source: string
  readonly given: string
  readonly set: string
}

export function sourceLooser(looser: Looser): BuildError {
  const { cls, source, given, set } = looser
  return new BuildError(
    'knowledge-source-looser',
    `${cls} is ${set}, but its source ${source} says ${given}, which is looser. A source may be ` +
      `stricter than its set, never looser: write .dataClass('${set}') or a stricter class.`,
  )
}

export function unknownConnection(cls: string, connection: string): BuildError {
  return new BuildError(
    'knowledge-unknown-connection',
    `${cls} reads source('${connection}', ...), but config/connections.ts has no connection ` +
      `${connection}. Add it there, or name a connection it has.`,
  )
}
