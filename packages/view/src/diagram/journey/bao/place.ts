import type { Personality } from '../../../state/story/personality/personality.js'
import { beatAt } from '../../../state/story/story-clock.js'
import { pointAlong } from '../dot/curves.js'
import { reelPoses, type ReelMoment, type ReelPose } from '../dot/reel-poses.js'
import type { Route } from '../dot/places.js'
import type { Leg } from '../dot/routes.js'
import { cheerLook } from './cheers.js'
import { gestureAt, gestureOf, type BaoLook, type BaoTokens, type Gesture } from './gestures.js'
import { travelPose } from './travel.js'

export interface BaoMoment extends ReelMoment {
  /** The kind of the step each beat is at, by the beat's index. */
  readonly steps: readonly (string | undefined)[]
  readonly bao: BaoTokens
  /** How Bao travels and cheers in this run, drawn once when the story loaded. */
  readonly personality: Personality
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
  /** How far the camera has moved in on him, 0 to 1: only for the big three quirks. */
  readonly closeUp: number
}

type Spot = Omit<BaoPlace, keyof BaoLook | 'closeUp'>

const mean = (values: readonly number[]): number =>
  values.reduce((sum, value) => sum + value, 0) / values.length

/**
 * One Bao from the reel's poses. Where the dot used to split before two steps at once, Bao stands between them and
 * watches both; and he never pours away at the end of a run, he celebrates there instead.
 */
const oneOf = (poses: readonly ReelPose[]): Spot | undefined => {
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

interface Walking {
  readonly leg: Leg | undefined
  readonly since: number
  readonly travel: number
}

/** The one route Bao is walking now, when a quirk may move him along it. */
const routeNow = (moment: BaoMoment, { leg, since, travel }: Walking): Route | undefined => {
  if (moment.reduced || leg === undefined || !leg.travels || leg.routes.length !== 1)
    return undefined
  return since >= 0 && since < travel ? leg.routes[0] : undefined
}

/** A quirky walk moves Bao along his one route by the quirk's own timing, inside the walk's time. */
const quirkOf = (moment: BaoMoment, index: number, walking: Walking) => {
  const route = routeNow(moment, walking)
  if (route === undefined) return undefined
  const p = walking.since / walking.travel
  const way = Math.cos(pointAlong(route, p).heading) >= 0 ? 1 : -1
  const pose = travelPose(moment.personality.travels[index] ?? 'trot', p, way)
  if (pose === undefined) return undefined
  const placed = pointAlong(route, pose.along)
  const x = placed.x + Math.cos(placed.heading) * pose.beyond
  return { x, y: placed.y + Math.sin(placed.heading) * pose.beyond, ...pose }
}

/** The fixed gesture's look, with a small success's cheer where the gesture is a plain rest. */
const lookOf = (
  moment: BaoMoment,
  index: number,
  at: Walking & { gesture: Gesture; duration: number },
) => {
  const { gesture, since, travel, duration } = at
  const look = gestureAt({
    gesture,
    since,
    travel,
    duration,
    reduced: moment.reduced,
    tokens: moment.bao,
  })
  const cheer = moment.personality.cheers[index]
  if (cheer === undefined || gesture !== 'rest' || moment.reduced) return look
  const cheering = cheerLook(cheer, since - travel, moment.bao)
  return { ...cheering, lift: cheering.lift + look.lift }
}

/** Bao at the reel's time t: where he stands from the routes, his fixed gesture and this run's personality. */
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
  const walking = {
    leg: moment.legs[index],
    since: moment.t - beat.start,
    travel: moment.reduced ? 0 : beat.travel,
  }
  const look = lookOf(moment, index, { ...walking, gesture, duration: beat.duration })
  const quirk = quirkOf(moment, index, walking)
  if (quirk === undefined) return { ...placed, ...look, closeUp: 0 }
  return { ...placed, ...quirk.look, x: quirk.x, y: quirk.y, closeUp: quirk.closeUp }
}
