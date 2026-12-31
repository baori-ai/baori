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

/**
 * The measured seconds of one check's items, start and build included. An item that is not listed counts as `other`.
 * setUp is what a runner needs before and after its items, lanes how many items it runs side by side, alone the items
 * it runs with nothing beside them, and longestFirst says that it starts the longest first and not in name order.
 */
export const weightsOf = (check) =>
  JSON.parse(readFileSync(join(import.meta.dirname, 'weights.json'), 'utf8'))[check]

const EVEN = { lanes: 1, other: 1, seconds: {} }

const secondsOf = (item, weights) => weights.seconds[item] ?? weights.other

/** A part of an item ("name#1/2") has no other item beside it, and neither has one the weights name. */
const runsAlone = (item, weights) => item.includes('#') || weights.alone?.includes(item) === true

const longestFirst = (items, weights) =>
  [...items].sort().sort((a, b) => secondsOf(b, weights) - secondsOf(a, weights))

const inRunOrder = (items, weights) =>
  weights.longestFirst === true ? longestFirst(items, weights) : [...items].sort()

/**
 * The seconds a runner is planned to need for its items. Each lane takes the next item when it is free, so a long item
 * that starts late counts whole, which a sum of the items would hide.
 */
export const plannedSeconds = (items, weights) => {
  const lanes = Array.from({ length: weights.lanes }, () => 0)
  let alone = 0
  for (const item of inRunOrder(items, weights)) {
    const seconds = secondsOf(item, weights)
    if (runsAlone(item, weights)) alone += seconds
    else lanes[lanes.indexOf(Math.min(...lanes))] += seconds
  }
  return alone + Math.max(...lanes)
}

/**
 * The items of the shard's slice, in the order they run: the longest item is dealt first, each to the slice that is done
 * soonest with it. Every runner deals the same list the same way, so each item is in exactly one slice, a new one that
 * was never measured included.
 */
export const sliceOf = (items, shard, weights = EVEN) => {
  if (shard === undefined) return [...items]
  const slices = Array.from({ length: shard.total }, () => ({ load: 0, items: [] }))
  for (const item of longestFirst(items, weights)) {
    const ends = slices.map((one) => plannedSeconds([...one.items, item], weights))
    const soonest = Math.min(...ends)
    const least = slices
      .filter((_, at) => ends[at] === soonest)
      .reduce((best, one) => (one.load < best.load ? one : best))
    least.load += secondsOf(item, weights)
    least.items.push(item)
  }
  return inRunOrder(slices[shard.index - 1].items, weights)
}
