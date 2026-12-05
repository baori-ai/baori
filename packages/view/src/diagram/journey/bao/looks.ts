import { clamp01, ease } from '../dot/curves.js'
import type { BaoLook, Gesture, GestureMoment } from './gestures.js'

export const STILL: BaoLook = {
  eyes: 'open',
  lift: 0,
  spin: 0,
  tilt: 0,
  squashX: 1,
  squashY: 1,
  lookX: 0,
  lookY: 0,
  orbit: 0,
  brackets: 0,
  z: 0,
  zRise: 0,
}

const TROT_HEIGHT = 3
const HOP_HEIGHT = 30
const WAGS = 3
const WAG_LEAN = 9
const GLANCE = 2.5
const LIE = { x: 0.14, y: 0.24 }
const SIT = { x: 0.06, y: 0.1 }
const STRETCH = { x: 0.08, y: 0.16 }
const Z_RISE = 8

interface Local {
  /** Time since Bao landed at the step. */
  readonly a: number
  /** How long he stays there once landed. */
  readonly stay: number
  readonly moment: GestureMoment
}

export const localOf = (moment: GestureMoment): Local => ({
  a: moment.since - moment.travel,
  stay: Math.max(0, moment.duration - moment.travel),
  moment,
})

export const trot = ({ since, travel, tokens }: GestureMoment): number =>
  since < 0 || since >= travel
    ? 0
    : TROT_HEIGHT * Math.abs(Math.sin((Math.PI * since) / tokens.trot))

/** A share that rises over a sixth of `length` from `from` and falls the same way before its end. */
const swell = (a: number, from: number, length: number): number =>
  a < from || a > from + length
    ? 0
    : Math.min(1, (6 * (a - from)) / length, (6 * (from + length - a)) / length)

const nap = ({ a, stay, moment }: Local): BaoLook => {
  const { tokens } = moment
  const lie = moment.reduced ? 1 : ease(clamp01(a / tokens.settle))
  const ring = stay - tokens.stretch
  if (moment.reduced || a < ring) {
    const zAt = moment.reduced ? 0 : (Math.max(0, a) % tokens.z) / tokens.z
    return {
      ...STILL,
      eyes: a < 0 && !moment.reduced ? 'open' : 'nap',
      squashX: 1 + LIE.x * lie,
      squashY: 1 - LIE.y * lie,
      z: a < 0 ? 0 : lie * (1 - zAt),
      zRise: Z_RISE * zAt,
    }
  }
  const up = Math.sin(clamp01((a - ring) / tokens.stretch) * Math.PI)
  return {
    ...STILL,
    eyes: a - ring < tokens.stretch / 2 ? 'wide' : 'happy',
    squashX: 1 - STRETCH.x * up,
    squashY: 1 + STRETCH.y * up,
  }
}

const watch = ({ a, moment }: Local): BaoLook => {
  const sit = moment.reduced ? 1 : ease(clamp01(a / moment.tokens.settle))
  return { ...STILL, squashX: 1 + SIT.x * sit, squashY: 1 - SIT.y * sit, lookY: -GLANCE * sit }
}

const glance = ({ moment }: Local): BaoLook => {
  const p = moment.travel === 0 ? 1 : clamp01(moment.since / moment.travel)
  const looking = moment.reduced || (p > 0.3 && p < 0.8)
  return looking ? { ...STILL, lookX: -GLANCE, lookY: 1 } : STILL
}

const think = ({ a, stay, moment }: Local): BaoLook => {
  const { tokens, reduced } = moment
  if (reduced) return { ...STILL, brackets: 1 }
  const closed =
    ease(clamp01(a / tokens.settle)) *
    (1 - ease(clamp01((a - stay + tokens.settle) / tokens.settle)))
  const spinning = a > tokens.settle / 3 && a < stay - tokens.settle
  return {
    ...STILL,
    brackets: a < 0 ? 0 : closed,
    eyes: spinning ? 'spin' : 'open',
    orbit: spinning ? (2 * Math.PI * a) / tokens.eyes : 0,
  }
}

const celebrate = ({ a, moment }: Local): BaoLook => {
  const { tokens, reduced } = moment
  if (reduced) return { ...STILL, eyes: 'happy' }
  if (a < 0) return STILL
  const hop = clamp01(a / tokens.hop)
  const wag = swell(a, tokens.hop, tokens.wag)
  return {
    ...STILL,
    eyes: 'happy',
    lift: HOP_HEIGHT * Math.sin(Math.PI * hop),
    spin: hop < 1 ? 360 * ease(hop) : 0,
    tilt: WAG_LEAN * wag * Math.sin((2 * Math.PI * WAGS * (a - tokens.hop)) / tokens.wag),
  }
}

const both = ({ a, stay, moment }: Local): BaoLook => {
  if (a < 0) return STILL
  const first = moment.reduced || a < stay / 2
  return { ...STILL, lookY: first ? -GLANCE : GLANCE }
}

export const LOOKS: Readonly<Record<Gesture, (local: Local) => BaoLook>> = {
  nap,
  watch,
  glance,
  think,
  celebrate,
  both,
  rest: () => STILL,
}
