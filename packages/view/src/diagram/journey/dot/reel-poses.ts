import { beatAt } from '../../../state/story/story-clock.js'
import { dotPoses, type DotPose, type DotTokens } from './pose.js'
import { ringOf, ringPose, type RingPose, type RingTokens } from './ring.js'
import type { Leg } from './routes.js'

export interface ReelBeat {
  readonly kind: string
  readonly start: number
  readonly travel: number
  readonly duration: number
  readonly stamps: readonly { readonly text: string }[]
}

export interface ReelMoment {
  readonly beats: readonly ReelBeat[]
  readonly legs: readonly Leg[]
  readonly t: number
  readonly camera: number
  readonly reduced: boolean
  readonly completed: boolean
  readonly tokens: DotTokens & { readonly ring: RingTokens }
}

export interface ReelPose extends DotPose {
  readonly ring: RingPose
}

const SHRINKS_BEFORE = new Set(['inner', 'surface'])
const SHRINKS_AFTER = new Set(['dive', 'inner'])
const ROOM_WHEN_STOPPED = 2

const stampsBefore = (beats: readonly ReelBeat[], index: number): number =>
  beats.slice(0, index).reduce((sum, { stamps }) => sum + stamps.length, 0)

/** The poses of every dot at the reel's time t, from the beat in play and its leg. */
export const reelPoses = (moment: ReelMoment): readonly ReelPose[] => {
  const { beats, legs, t } = moment
  const index = beatAt(beats, t)
  const beat = beats[index]
  const leg = legs[index]
  if (beat === undefined || leg === undefined) return []
  const before = stampsBefore(beats, index)
  const all = stampsBefore(beats, beats.length)
  const ring = ringPose(
    ringOf(beat.kind, beat.stamps),
    { since: t - beat.start, reduced: moment.reduced },
    moment.tokens.ring,
  )
  const poses = dotPoses({
    leg,
    start: beat.start,
    travel: beat.travel,
    t,
    camera: moment.camera,
    reduced: moment.reduced,
    gathered: {
      before,
      after: before + beat.stamps.length,
      of: moment.completed ? all : all + ROOM_WHEN_STOPPED,
    },
    inside: { before: SHRINKS_BEFORE.has(beat.kind), after: SHRINKS_AFTER.has(beat.kind) },
    pours: beat.kind === 'finish' && moment.completed,
    tokens: moment.tokens,
  })
  return poses.map((pose) => ({ ...pose, ring }))
}
