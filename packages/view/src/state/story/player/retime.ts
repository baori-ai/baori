import { beatAt } from '../story-clock.js'
import { totalOf, type Timing } from '../timing.js'

/** A story time in another timing of the same beats: the same beat, at the same share of it. */
export const retimeAt = (from: readonly Timing[], to: readonly Timing[], t: number): number => {
  const end = totalOf(to)
  if (t >= totalOf(from)) return end
  const index = beatAt(from, t)
  const was = from[index]
  const now = to[index]
  if (was === undefined || now === undefined) return Math.min(end, t)
  const share = was.duration === 0 ? 0 : (t - was.start) / was.duration
  return now.start + share * now.duration
}
