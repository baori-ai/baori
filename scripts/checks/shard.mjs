// One slice of a long check, so CI runs it on several runners at once. BAORI_SHARD=i/n (1 <= i <= n) picks slice i of
// n; unset, a runner runs everything, so a laptop and the pre-push hook run the whole check as before.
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

/** The items of the shard's slice, dealt round robin over the sorted list so each slice gets a share of each kind. */
export const sliceOf = (items, shard) =>
  shard === undefined
    ? [...items]
    : [...items].sort().filter((_, at) => at % shard.total === shard.index - 1)
