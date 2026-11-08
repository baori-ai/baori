import { clamp01, ease, landing, mix, pointAlong, speed, type Placed } from './curves.js'
import type { Leg } from './routes.js'

/** The dot's measures, read from the --drop-* and --duration-* tokens. */
export interface DotTokens {
  readonly counter: number
  readonly minOnScreen: number
  readonly growStep: number
  readonly growMax: number
  readonly stretch: number
  readonly twin: number
  readonly inside: number
  readonly breath: number
  readonly breathing: number
  readonly slosh: number
  readonly settle: number
  readonly land: number
  readonly ripple: number
  readonly level: number
  readonly pour: number
}

export interface PoseInput {
  readonly leg: Leg
  readonly start: number
  readonly travel: number
  readonly t: number
  readonly camera: number
  readonly reduced: boolean
  readonly gathered: { readonly before: number; readonly after: number; readonly of: number }
  readonly inside: { readonly before: boolean; readonly after: boolean }
  readonly pours: boolean
  readonly tokens: DotTokens
}

export interface DotPose extends Placed {
  readonly scale: number
  readonly stretchX: number
  readonly stretchY: number
  readonly tilt: number
  readonly level: number
  readonly opacity: number
  readonly ripple: { readonly scale: number; readonly opacity: number }
}

/** The dot's box at camera scale 1, in drawing units: the floor below keeps it readable. */
export const DOT_BOX = 22
const EMPTY = 0.2
const LEVEL_DELAY = 40
const RIPPLE_GROWTH = 1.2
const RIPPLE_START = 0.6

interface Moment {
  readonly p: number
  readonly since: number
  readonly travel: number
}

const momentOf = ({ leg, start, travel, t, reduced }: PoseInput): Moment => {
  const moving = leg.travels && !reduced ? travel : 0
  const local = t - start
  return { p: moving === 0 ? 1 : clamp01(local / moving), since: local - moving, travel: moving }
}

const sizeOf = (input: PoseInput, { p, since }: Moment): number => {
  const { tokens, camera, gathered, leg, reduced } = input
  const grow = Math.min(
    tokens.growMax,
    1 + tokens.growStep * (since >= 0 ? gathered.after : gathered.before),
  )
  const share = reduced ? 1 : ease(p)
  const twin = mix(leg.twinsBefore ? tokens.twin : 1, leg.twinsAfter ? tokens.twin : 1, share)
  const inner = mix(
    input.inside.before ? tokens.inside : 1,
    input.inside.after ? tokens.inside : 1,
    share,
  )
  const floor = tokens.minOnScreen / (DOT_BOX * camera)
  return Math.max(floor, camera ** -tokens.counter * grow * twin * inner)
}

const breathOf = ({ tokens, reduced }: PoseInput, { p, since }: Moment): number => {
  if (reduced || p < 1 || since < tokens.land) return 1
  const phase = ((since - tokens.land) % tokens.breathing) / tokens.breathing
  return 1 + (tokens.breath * (1 - Math.cos(phase * Math.PI * 2))) / 2
}

const pourOf = ({ pours, reduced, tokens }: PoseInput, { since }: Moment): number => {
  if (!pours || since < 0) return 1
  return reduced ? 0 : 1 - clamp01(since / tokens.pour)
}

const levelOf = ({ gathered, reduced, tokens }: PoseInput, { since }: Moment): number => {
  const step = reduced ? 1 : landing(clamp01((since - LEVEL_DELAY) / tokens.level))
  const count = since < 0 ? gathered.before : mix(gathered.before, gathered.after, step)
  return EMPTY + (1 - EMPTY) * Math.min(1, count / Math.max(1, gathered.of))
}

const stretchOf = ({ tokens, reduced }: PoseInput, { p, since, travel }: Moment): number[] => {
  if (p < 1) return [1 + tokens.stretch * speed(p), 1 / (1 + tokens.stretch * speed(p))]
  if (reduced || travel === 0 || since < 0 || since >= tokens.land) return [1, 1]
  const squash = Math.sin((since / tokens.land) * Math.PI) * (1 - since / tokens.land)
  return [1 + 0.15 * squash, 1 - 0.12 * squash]
}

const tiltOf = (input: PoseInput, moment: Moment, heading: number): number => {
  const { tokens, reduced } = input
  if (reduced) return 0
  const way = Math.cos(heading) >= 0 ? 1 : -1
  if (moment.p < 1) return tokens.slosh * speed(moment.p) * way
  if (moment.travel === 0 || moment.since < 0 || moment.since >= tokens.settle) return 0
  const d = moment.since / tokens.settle
  return -tokens.slosh * 0.8 * way * Math.exp(-4 * d) * Math.cos(d * Math.PI * 3.5)
}

const rippleOf = (input: PoseInput, moment: Moment, size: number): DotPose['ripple'] => {
  const q = moment.since / input.tokens.ripple
  const shows = !input.reduced && !input.pours && moment.travel > 0 && q >= 0 && q <= 1
  return shows
    ? { scale: size * (1 + RIPPLE_GROWTH * q), opacity: RIPPLE_START * (1 - q) }
    : { scale: size, opacity: 0 }
}

/** Every dot's pose at story time t: a pure function, so pause, speed and reduced motion are free. */
export const dotPoses = (input: PoseInput): readonly DotPose[] => {
  const moment = momentOf(input)
  const size = sizeOf(input, moment)
  const pour = pourOf(input, moment)
  const [stretchX = 1, stretchY = 1] = stretchOf(input, moment)
  const merged = moment.p >= 1 && input.leg.travels && !input.leg.twinsAfter
  return input.leg.routes.map((route, at) => {
    const placed = pointAlong(route, input.leg.travels ? ease(moment.p) : 1)
    return {
      ...placed,
      scale: size * pour * breathOf(input, moment),
      stretchX,
      stretchY,
      tilt: tiltOf(input, moment, placed.heading),
      level: levelOf(input, moment),
      opacity: (merged && at > 0) || pour === 0 ? 0 : 1,
      ripple: rippleOf(input, moment, size),
    }
  })
}
