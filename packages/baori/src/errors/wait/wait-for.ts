import { BuildError } from '../BuildError.js'
import { place, type Where } from '../where.js'

/** A waitFor within that is no duration. */
export function waitForBadWithin(where: Where, value: unknown): BuildError {
  return new BuildError(
    'wait-for-bad-within',
    `${where.cls} ${place(where)} has within = ${JSON.stringify(value)}, but within is a duration ` +
      "such as '30s', '24h' or '7d'. Write it that way, or leave it out to take deadlines.webhook.",
  )
}

/** A waitFor within below the park threshold, which a wait would sleep through instead of parking. */
export function waitForWithinShort(where: Where, value: string, threshold: number): BuildError {
  return new BuildError(
    'wait-for-within-short',
    `${where.cls} ${place(where)} waits within ${value}, which is under the park threshold of ` +
      `${String(threshold)}s. Give it at least ${String(threshold)}s, or use a wait line for a short pause.`,
  )
}

/** A waitFor within above 365 days. */
export function waitForWithinLong(where: Where, value: string): BuildError {
  return new BuildError(
    'wait-for-within-long',
    `${where.cls} ${place(where)} waits within ${value}, which is more than 365 days. ` +
      'Give it 365 days (365d) or less, or leave it out to take deadlines.webhook.',
  )
}
