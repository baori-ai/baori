// One slice of a long check, so CI runs it on several runners at once. BAORI_SHARD=i/n (1 <= i <= n) picks slice i of
// n; unset, a runner runs everything, so a laptop and the pre-push hook run the whole check as before. The slices are
// dealt by the seconds each item took on a CI runner (weights.json), so none of them waits for one long package.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

/** The shard BAORI_SHARD names, or undefined when it is unset; a malformed value is refused with the fix. */
export function shardOf(env = process.env) {
  const value = env.BAORI_SHARD
  if (value === undefined || value === '') return undefined
  const match = /^(\d+)\/(\d+)$/u.exec(value)
  const index = Number(match?.[1])
  const total = Number(match?.[2])
  if (match === null || index < 1 || index > total)
    throw new Error(`BAORI_SHARD is i/n with 1 <= i <= n, such as 1/2, not "${value}"`)
  return { index, total }
}

/** The measured seconds of one check's items. An item that is not listed counts as `other` seconds. */
export const weightsOf = (check) =>
  JSON.parse(readFileSync(join(import.meta.dirname, 'weights.json'), 'utf8'))[check]

const EVEN = { other: 1, seconds: {} }

/**
 * The items of the shard's slice: the longest item goes first, each to the slice with the least so far. Every runner
 * deals the same list the same way, so each item is in exactly one slice, a new one that was never measured included.
 */
export const sliceOf = (items, shard, weights = EVEN) => {
  if (shard === undefined) return [...items]
  const weigh = (item) => weights.seconds[item] ?? weights.other
  const slices = Array.from({ length: shard.total }, () => ({ load: 0, items: [] }))
  for (const item of [...items].sort().sort((a, b) => weigh(b) - weigh(a))) {
    const least = slices.reduce((best, one) => (one.load < best.load ? one : best))
    least.load += weigh(item)
    least.items.push(item)
  }
  return slices[shard.index - 1].items.sort()
}
