import { beatAt } from '../../../state/story/story-clock.js'
import { reelPoses, type ReelMoment, type ReelPose } from '../dot/reel-poses.js'
import { gestureAt, gestureOf, type BaoLook, type BaoTokens } from './gestures.js'

export interface BaoMoment extends ReelMoment {
  /** The kind of the step each beat is at, by the beat's index. */
  readonly steps: readonly (string | undefined)[]
  readonly bao: BaoTokens
}

/** Where Bao stands and how he looks: one figure, never split. */
export interface BaoPlace extends BaoLook {
  readonly x: number
  readonly y: number
  readonly scale: number
  readonly stretchX: number
  readonly stretchY: number
  readonly opacity: number
  readonly ring: ReelPose['ring']
}

const mean = (values: readonly number[]): number =>
  values.reduce((sum, value) => sum + value, 0) / values.length

/**
 * One Bao from the reel's poses. Where the dot used to split before two steps at once, Bao stands between them and
 * watches both; and he never pours away at the end of a run, he celebrates there instead.
 */
const oneOf = (poses: readonly ReelPose[]): Omit<BaoPlace, keyof BaoLook> | undefined => {
  const seen = poses.filter(({ opacity }) => opacity > 0)
  const [first] = seen
  if (first === undefined) return undefined
  return {
    x: mean(seen.map(({ x }) => x)),
    y: mean(seen.map(({ y }) => y)),
    scale: first.scale,
    stretchX: first.stretchX,
    stretchY: first.stretchY,
    opacity: 1,
    ring: first.ring,
  }
}

/** Bao at the reel's time t: where he stands from the dot's routes, and his fixed gesture for the beat in play. */
export const baoAt = (moment: BaoMoment): BaoPlace | undefined => {
  const placed = oneOf(reelPoses({ ...moment, completed: false }))
  const index = beatAt(moment.beats, moment.t)
  const beat = moment.beats[index]
  if (placed === undefined || beat === undefined) return undefined
  const gesture = gestureOf({
    kind: beat.kind,
    step: moment.steps[index],
    completed: moment.completed,
  })
  const look = gestureAt({
    gesture,
    since: moment.t - beat.start,
    travel: moment.reduced ? 0 : beat.travel,
    duration: beat.duration,
    reduced: moment.reduced,
    tokens: moment.bao,
  })
  return { ...placed, ...look }
}
