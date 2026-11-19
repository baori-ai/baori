import { BuildError } from '../BuildError.js'
import { place, type Where } from '../where.js'

export function loopValueAtBuild(
  id: string,
  kind: 'each' | 'reduce',
  name: 'item' | 'carried',
): BuildError {
  return new BuildError(
    'loop-value-at-build',
    `The ${kind} line ${id} reads the ${name} while the flow is built, before any item exists. ` +
      `Read it in a mapping of an inner step instead: .with((c) => c.${name}).`,
  )
}

export function loopListNotList(where: Where, kind: string, why: string): BuildError {
  return new BuildError(
    'loop-list-not-list',
    `The ${kind} line ${where.key} ${place(where)} cannot go through its list: ${why}. ` +
      `Name a list the context holds, such as (c) => c.input.lines.`,
  )
}

/** Why a loop's key, or a key inside a loop, clashes: another line has it, or a loop keeps it. */
export function loopKeyClash(where: Where, taken: string): BuildError {
  return new BuildError(
    'loop-key-clash',
    `${where.cls} has the key ${where.key} ${place(where)}, ${taken}. ` +
      `Give it another key: a new id on the loop line, or another key on the step class.`,
  )
}

/** A research line whose rounds, branches or branch deadline is not one it can keep. */
export function researchBadCaps(where: Where): BuildError {
  return new BuildError(
    'research-bad-caps',
    `The research line ${where.key} ${place(where)} has caps it cannot keep. ` +
      `Give rounds and branches as whole numbers of at least 1 and branchWithin as a deadline such as 30s, 5m or 1h.`,
  )
}
